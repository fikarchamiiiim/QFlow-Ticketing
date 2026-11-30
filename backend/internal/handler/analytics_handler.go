package handler

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"github.com/qflow/backend/internal/middleware"
	"github.com/qflow/backend/internal/service"
)

// AnalyticsHandler exposes daily/date-range SLA metrics and CSV export endpoints.
type AnalyticsHandler struct {
	svc *service.AnalyticsService
}

func NewAnalyticsHandler(svc *service.AnalyticsService) *AnalyticsHandler {
	return &AnalyticsHandler{svc: svc}
}

func (h *AnalyticsHandler) Summary(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	branchID, err := uuid.Parse(c.Param("branchId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid branchId", nil))
		return
	}

	summary, err := h.svc.GetSummary(c.Request.Context(), actor, branchID, c.Query("from"), c.Query("to"))
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, summary)
}

func (h *AnalyticsHandler) ExportCSV(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	branchID, err := uuid.Parse(c.Param("branchId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid branchId", nil))
		return
	}

	branch, fromStr, toStr, rows, err := h.svc.ListExportRows(c.Request.Context(), actor, branchID, c.Query("from"), c.Query("to"))
	if err != nil {
		Error(c, err)
		return
	}

	filename := fmt.Sprintf("qflow-analytics-%s-%s-to-%s.csv", sanitizeFilenamePart(branch.Code), fromStr, toStr)
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Status(http.StatusOK)

	w := csv.NewWriter(c.Writer)
	_ = w.Write([]string{
		"queue_date",
		"ticket_number",
		"service_code",
		"service_name",
		"counter_code",
		"priority",
		"status",
		"wait_seconds",
		"service_duration_seconds",
		"created_at",
		"called_at",
		"completed_at",
	})

	for _, row := range rows {
		waitStr := ""
		if row.WaitSeconds != nil {
			waitStr = strconv.Itoa(*row.WaitSeconds)
		}
		durStr := ""
		if row.ServiceDurationSeconds != nil {
			durStr = strconv.Itoa(*row.ServiceDurationSeconds)
		}
		calledStr := ""
		if row.CalledAt != nil {
			calledStr = row.CalledAt.Format(time.RFC3339)
		}
		completedStr := ""
		if row.CompletedAt != nil {
			completedStr = row.CompletedAt.Format(time.RFC3339)
		}
		_ = w.Write([]string{
			sanitizeCSVCell(row.QueueDate),
			sanitizeCSVCell(row.TicketNumber),
			sanitizeCSVCell(row.ServiceCode),
			sanitizeCSVCell(row.ServiceName),
			sanitizeCSVCell(row.CounterCode),
			sanitizeCSVCell(string(row.Priority)),
			sanitizeCSVCell(string(row.Status)),
			waitStr,
			durStr,
			row.CreatedAt.Format(time.RFC3339),
			calledStr,
			completedStr,
		})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		_ = c.Error(err)
	}
}

func sanitizeFilenamePart(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' {
			b.WriteByte(ch)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "branch"
	}
	return b.String()
}

func sanitizeCSVCell(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	default:
		return s
	}
}
