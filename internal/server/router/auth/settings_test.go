package auth

import (
	"net/http"
	"testing"
	"time"

	"github.com/anyshake/observer/config"
	"github.com/anyshake/observer/internal/testsupport"
	"github.com/anyshake/observer/pkg/logger"
)

func TestLoginSettings(t *testing.T) {
	logger.Init()
	ctx := t.Context()
	_, handler := testsupport.OpenDAO(t)
	if _, err := handler.SysUserCreate(ctx, "guest", "GoodPass1!", false); err != nil {
		t.Fatal(err)
	}
	h := newAuthService(t, handler)
	preauth := func() map[string]any {
		t.Helper()
		_, _, result, err := h.preAuth(ctx, "source", time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		return result.(map[string]any)
	}
	login := func(data map[string]any, validProof bool) int {
		t.Helper()
		id := data["challenge_id"].(string)
		challenge, _ := h.authChallengePool.Get(id)
		solution := "invalid"
		if validProof {
			solution = solveChallenge(challenge)
		}
		pair, err := h.getSharedKeyPair(time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		s := loginSession{pair: pair, id: pair.getKeyPairId()}
		secret, nonce, payload := s.material(mustCredential(t, "guest", "GoodPass1!"))
		code, _, _ := h.login(ctx, s.id, secret, nonce, id, solution, "", "", payload, "agent", "127.0.0.1")
		return code
	}
	data := preauth()
	if data["captcha_enabled"] != true || data["captcha_img"] == "" || data["login_message"] != "" || login(data, true) != http.StatusUnauthorized {
		t.Fatal("default login must require CAPTCHA")
	}
	if err := config.CaptchaEnabled.Set(ctx, handler, false); err != nil {
		t.Fatal(err)
	}
	if err := config.LoginMessage.Set(ctx, handler, "Public guest"); err != nil {
		t.Fatal(err)
	}
	data = preauth()
	if data["captcha_enabled"] != false || data["captcha_img"] != "" || data["captcha_id"] != "" || data["login_message"] != "Public guest" {
		t.Fatal("unexpected public login settings")
	}
	if login(data, false) != http.StatusUnauthorized || login(preauth(), true) != http.StatusOK {
		t.Fatal("PoW must remain mandatory without CAPTCHA")
	}
}
