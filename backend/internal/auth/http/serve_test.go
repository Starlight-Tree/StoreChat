package http

import (
	"context"

	"github.com/gin-gonic/gin"

	"storechat/internal/http/api"
)

// loginOnly は、契約のうち、ログインだけを実装したもの。
type loginOnly struct {
	api.StrictServerInterface
	handlers *Handlers
}

func (l loginOnly) Login(ctx context.Context, request api.LoginRequestObject) (api.LoginResponseObject, error) {
	return l.handlers.Login(ctx, request)
}

// serveLogin は、組み立て（internal/http）と同じ生成の受け口で、要求を入口に渡し、返事を書く。
func serveLogin(h *Handlers, c *gin.Context) {
	api.NewStrictHandler(loginOnly{handlers: h}, nil).Login(c)
}
