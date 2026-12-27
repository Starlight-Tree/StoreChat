// Package http は、覚えている設定の入口（/me/preferences）。docs/adr/0077-remembered-answers.md、docs/adr/0033-feature-entrances.md。
// 読むのも消すのも、ログインした本人の分だけ。
package http

import (
	"context"

	"storechat/internal/analytics"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
	"storechat/internal/preference"
)

// Store は、その人の覚えている設定。入口が使う操作だけを、使う側のここで宣言する。
type Store interface {
	Of(ctx context.Context, userID int) ([]preference.Preference, error)
	Forget(ctx context.Context, userID int, id int64) (bool, error)
	ForgetAnswers(ctx context.Context, userID int) error
	SetCompare(ctx context.Context, userID int, compare analytics.Comparison) error
}

// Handlers は、覚えている設定の入口。
type Handlers struct{ store Store }

// New は、覚えている設定の入口を作る。
func New(store Store) *Handlers { return &Handlers{store: store} }

// GetPreferences は GET /me/preferences。聞き返しへの答え（新しい順）と、選んだ比べ方。
func (h *Handlers) GetPreferences(ctx context.Context, _ api.GetPreferencesRequestObject) (api.GetPreferencesResponseObject, error) {
	ctx = httpkit.RequestContext(ctx)
	saved, err := h.store.Of(ctx, httpkit.UserID(ctx))
	if err != nil {
		return nil, err
	}
	response := api.GetPreferences200JSONResponse{Answers: []api.RememberedAnswer{}, Compare: api.DefaultComparisonNone}
	for _, one := range saved {
		if one.Kind == preference.Compare {
			response.Compare = api.DefaultComparison(one.Value.Compare)
			continue
		}
		response.Answers = append(response.Answers, api.RememberedAnswer{PreferenceId: one.ID, Kind: api.PreferenceKind(one.Kind),
			Asked: one.Asked(), Answer: one.Answer(), RememberedAt: one.RememberedAt})
	}
	return response, nil
}

// DeletePreference は DELETE /me/preferences/{preference_id}。ほかの人の番号も、ない番号と同じ 404。
func (h *Handlers) DeletePreference(ctx context.Context, request api.DeletePreferenceRequestObject) (api.DeletePreferenceResponseObject, error) {
	ctx = httpkit.RequestContext(ctx)
	done, err := h.store.Forget(ctx, httpkit.UserID(ctx), request.PreferenceId)
	if err != nil {
		return nil, err
	}
	if !done {
		return api.DeletePreference404JSONResponse{Code: api.ErrorCodeNotFound, Message: "その設定は、もうありません。"}, nil
	}
	return api.DeletePreference204Response{}, nil
}

// DeletePreferences は DELETE /me/preferences。聞き返しへの答えを全部消す。比べ方は変えない。
func (h *Handlers) DeletePreferences(ctx context.Context, _ api.DeletePreferencesRequestObject) (api.DeletePreferencesResponseObject, error) {
	ctx = httpkit.RequestContext(ctx)
	if err := h.store.ForgetAnswers(ctx, httpkit.UserID(ctx)); err != nil {
		return nil, err
	}
	return api.DeletePreferences204Response{}, nil
}

// UpdateDefaultComparison は PUT /me/preferences/compare。知らない比べ方は 400。
func (h *Handlers) UpdateDefaultComparison(ctx context.Context, request api.UpdateDefaultComparisonRequestObject) (api.UpdateDefaultComparisonResponseObject, error) {
	ctx = httpkit.RequestContext(ctx)
	if request.Body == nil || !request.Body.Compare.Valid() {
		return api.UpdateDefaultComparison400JSONResponse{BadRequestJSONResponse: httpkit.InvalidRequest()}, nil
	}
	compare := analytics.Comparison(request.Body.Compare)
	if request.Body.Compare == api.DefaultComparisonNone {
		compare = ""
	}
	if err := h.store.SetCompare(ctx, httpkit.UserID(ctx), compare); err != nil {
		return nil, err
	}
	return api.UpdateDefaultComparison204Response{}, nil
}
