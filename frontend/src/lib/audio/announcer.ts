export interface AnnouncementItem {
	ticketNumber: string;
	counterName: string;
	serviceName?: string;
}

function spellTicketDigits(ticketNumber: string): string {
	// e.g. "B-015" -> "B, kosong satu lima"
	const digitWords: Record<string, string> = {
		'0': 'kosong',
		'1': 'satu',
		'2': 'dua',
		'3': 'tiga',
		'4': 'empat',
		'5': 'lima',
		'6': 'enam',
		'7': 'tujuh',
		'8': 'delapan',
		'9': 'sembilan'
	};
	return ticketNumber
		.split('')
		.map((ch) => (ch === '-' ? ' ' : (digitWords[ch] ?? ch)))
		.join(' ');
}

export class AudioAnnouncer {
	private queue: AnnouncementItem[] = [];
	private playing = false;
	private unlocked = false;
	private audioCtx: AudioContext | null = null;

	isUnlocked(): boolean {
		return this.unlocked;
	}

	async unlock(): Promise<void> {
		this.unlocked = true;
		if (typeof window !== 'undefined') {
			const Ctx =
				window.AudioContext ||
				(window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
			if (Ctx && !this.audioCtx) {
				this.audioCtx = new Ctx();
			}
			if (this.audioCtx && this.audioCtx.state === 'suspended') {
				await this.audioCtx.resume();
			}
		}
		await this.playDingDong();
	}

	enqueue(item: AnnouncementItem): void {
		if (!this.unlocked) return;
		this.queue.push(item);
		if (!this.playing) {
			void this.processNext();
		}
	}

	private async processNext(): Promise<void> {
		const next = this.queue.shift();
		if (!next) {
			this.playing = false;
			return;
		}
		this.playing = true;
		try {
			await this.playDingDong();
			await this.speakIndonesian(next);
		} catch {
			// continue processing queue even if TTS fails
		}
		void this.processNext();
	}

	private async playDingDong(): Promise<void> {
		// Try /audio/dingdong.mp3 first; fall back to crisp Web Audio API two-tone chime
		if (typeof Audio !== 'undefined') {
			try {
				await new Promise<void>((resolve, reject) => {
					const audio = new Audio('/audio/dingdong.mp3');
					audio.onended = () => resolve();
					audio.onerror = () => reject(new Error('audio file unavailable'));
					void audio.play().catch(reject);
				});
				return;
			} catch {
				// fallback to synthesized chime
			}
		}

		if (!this.audioCtx) return;
		const ctx = this.audioCtx;
		const now = ctx.currentTime;

		const playTone = (freq: number, start: number, dur: number) => {
			const osc = ctx.createOscillator();
			const gain = ctx.createGain();
			osc.type = 'sine';
			osc.frequency.setValueAtTime(freq, start);
			gain.gain.setValueAtTime(0.001, start);
			gain.gain.exponentialRampToValueAtTime(0.25, start + 0.02);
			gain.gain.exponentialRampToValueAtTime(0.001, start + dur);
			osc.connect(gain);
			gain.connect(ctx.destination);
			osc.start(start);
			osc.stop(start + dur);
		};

		playTone(659.25, now, 0.28); // E5
		playTone(523.25, now + 0.25, 0.45); // C5
		await new Promise((r) => setTimeout(r, 720));
	}

	private speakIndonesian(item: AnnouncementItem): Promise<void> {
		if (typeof window === 'undefined' || !('speechSynthesis' in window)) {
			return Promise.resolve();
		}
		return new Promise<void>((resolve) => {
			const text = `Nomor antrean ${spellTicketDigits(item.ticketNumber)}, silakan menuju ke ${item.counterName}`;
			const utter = new SpeechSynthesisUtterance(text);
			utter.lang = 'id-ID';
			utter.rate = 0.92;
			utter.pitch = 1.0;

			const timeout = setTimeout(resolve, 6500);
			utter.onend = () => {
				clearTimeout(timeout);
				resolve();
			};
			utter.onerror = () => {
				clearTimeout(timeout);
				resolve();
			};

			window.speechSynthesis.speak(utter);
		});
	}
}

export const announcer = new AudioAnnouncer();
