import http from 'k6/http';
import ws from 'k6/ws';
import { check, sleep } from 'k6';
import { Trend, Counter } from 'k6/metrics';

const BASE_HTTP = __ENV.BASE_HTTP_URL || 'http://localhost:8080';
const BASE_WS = __ENV.BASE_WS_URL || 'ws://localhost:8080';
const DEVICE_TOKEN_DISPLAY = __ENV.DISPLAY_TOKEN || 'display-pusat-01:dev-secret-123';
const ADMIN_USERNAME = __ENV.ADMIN_USERNAME || 'admin_pusat';
const ADMIN_PASSWORD = __ENV.ADMIN_PASSWORD || 'Password123!';
const DURATION = __ENV.LOAD_DURATION || '2m';

const wsPropagationMs = new Trend('ws_propagation_ms', true);
const wsSnapshotSynced = new Counter('ws_snapshot_synced');

export const options = {
  scenarios: {
    ws_clients: {
      executor: 'ramping-vus',
      exec: 'wsSubscriber',
      startVUs: 0,
      stages: [
        { duration: '15s', target: 200 },
        { duration: DURATION, target: 200 },
        { duration: '10s', target: 0 },
      ],
      gracefulRampDown: '5s',
    },
    rest_traffic: {
      executor: 'constant-arrival-rate',
      exec: 'restWorkload',
      rate: 50,
      timeUnit: '1s',
      duration: DURATION,
      preAllocatedVUs: 30,
      maxVUs: 100,
    },
  },
  thresholds: {
    http_req_duration: ['p(95)<100'],
    http_req_failed: ['rate==0'],
    ws_propagation_ms: ['p(95)<150'],
  },
};

export function setup() {
  const loginRes = http.post(
    `${BASE_HTTP}/api/v1/auth/login`,
    JSON.stringify({ username: ADMIN_USERNAME, password: ADMIN_PASSWORD }),
    { headers: { 'Content-Type': 'application/json' } }
  );
  check(loginRes, { 'setup login 200': (r) => r.status === 200 });
  const loginBody = loginRes.json();
  const token = loginBody.data.access_token;
  const branchId = loginBody.data.user.branch_id;

  return { token, branchId };
}

export function wsSubscriber() {
  const tktRes = http.post(
    `${BASE_HTTP}/api/v1/ws/ticket`,
    JSON.stringify({ scope: 'display', branch_code: 'RS-PUSAT' }),
    {
      headers: {
        'Content-Type': 'application/json',
        'X-Device-Token': DEVICE_TOKEN_DISPLAY,
      },
    }
  );
  if (!check(tktRes, { 'ws ticket 200': (r) => r.status === 200 })) {
    sleep(1);
    return;
  }

  const wsTicket = tktRes.json().data.ticket;
  const started = Date.now();
  let synced = false;

  const res = ws.connect(`${BASE_WS}/ws?ticket=${encodeURIComponent(wsTicket)}`, {}, function (socket) {
    socket.on('message', function (raw) {
      if (!synced) {
        const msg = JSON.parse(raw);
        if (msg.type === 'SNAPSHOT_SYNC') {
          synced = true;
          wsPropagationMs.add(Date.now() - started);
          wsSnapshotSynced.add(1);
        }
      }
    });

    socket.setTimeout(function () {
      socket.close();
    }, 15000);
  });

  check(res, { 'ws upgrade 101': (r) => r && r.status === 101 });
  sleep(0.5);
}

export function restWorkload(data) {
  const iter = __ITER % 4;
  let res;
  if (iter === 0) {
    res = http.get(`${BASE_HTTP}/api/v1/kiosk/RS-PUSAT/menu`);
  } else if (iter === 1) {
    res = http.get(`${BASE_HTTP}/api/v1/display/RS-PUSAT/snapshot`, {
      headers: { 'X-Device-Token': DEVICE_TOKEN_DISPLAY },
    });
  } else if (iter === 2) {
    res = http.get(`${BASE_HTTP}/api/v1/branches/${data.branchId}/counters`, {
      headers: { Authorization: `Bearer ${data.token}` },
    });
  } else {
    res = http.get(`${BASE_HTTP}/api/v1/branches/${data.branchId}/analytics/summary`, {
      headers: { Authorization: `Bearer ${data.token}` },
    });
  }

  check(res, {
    'status is 200': (r) => r.status === 200,
  });
}
