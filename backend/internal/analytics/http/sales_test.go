package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"storechat/internal/analytics"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
)

// T-159: 売上の API は、結果が多すぎる集計を 400 で断り、質問と同じ文を返す（docs/adr/0024-result-row-limit.md）
func TestSalesFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	respond := func(err error) (int, api.Error) {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodGet, "/sales", nil)
		response, failure := salesFailure(err)
		if failure != nil {
			httpkit.InternalError(c, failure) // 組み立て（internal/http）がすること
		} else if err := response.VisitGetSalesResponse(c.Writer); err != nil {
			t.Fatal(err)
		}
		var body api.Error
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatalf("本文が読めません: %v %q", err, recorder.Body.String())
		}
		return recorder.Code, body
	}

	t.Run("T-159 結果が多すぎる", func(t *testing.T) {
		status, body := respond(fmt.Errorf("売上を集計できません: %w", analytics.ErrTooManyRows))
		if status != http.StatusBadRequest || body.Code != api.ErrorCodeInvalidRequest ||
			body.Message != "結果が多すぎます。期間か、分け方を絞ってください。" {
			t.Errorf("得た: %d %+v", status, body)
		}
	})

	t.Run("指定の誤りは、これまでどおり 400", func(t *testing.T) {
		status, body := respond(analytics.ErrInvalidQuery)
		if status != http.StatusBadRequest || body.Message != "送った内容に誤りがあります。" {
			t.Errorf("得た: %d %+v", status, body)
		}
	})

	t.Run("ほかの失敗は 500", func(t *testing.T) {
		if status, _ := respond(errors.New("DB に届かない")); status != http.StatusInternalServerError {
			t.Errorf("得た: %d", status)
		}
	})
}
