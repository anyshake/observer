package config

import (
	"context"
	"errors"
	"unicode/utf8"

	"github.com/anyshake/observer/internal/dao/action"
)

var (
	CaptchaEnabled = authSetting[bool]{
		key: "captcha_enabled", name: "Graphical CAPTCHA", kind: action.Bool,
		description: "Require a graphical CAPTCHA in addition to proof of work (PoW). PoW is always required.",
		initial:     true, parse: GetConfigValBool,
	}
	JWTLifetimeHours = authSetting[int64]{
		key: "jwt_lifetime_hours", name: "JWT lifetime (hours)", kind: action.Int,
		description: "Lifetime of newly issued and refreshed tokens, in whole hours (1–168).",
		initial:     24, parse: func(value any) (int64, error) {
			hours, err := GetConfigValInt64(value)
			f, isFloat := value.(float64)
			if err != nil || hours < 1 || hours > 168 || (isFloat && f != float64(hours)) {
				return 0, errors.New("JWT lifetime must be a whole number of hours from 1 to 168")
			}
			return hours, nil
		},
	}
	LoginMessage = authSetting[string]{
		key: "login_message", name: "Public login message", kind: action.String,
		description: "Visible to everyone before sign-in. Leave blank to hide. Never include admin credentials or private information.",
		parse: func(value any) (string, error) {
			message, err := GetConfigValString(value)
			if utf8.RuneCountInString(message) > 500 {
				return "", errors.New("login message cannot exceed 500 characters")
			}
			return message, err
		},
	}
)

type authSetting[T any] struct {
	key, name, description string
	kind                   action.SettingType
	initial                T
	parse                  func(any) (T, error)
}

func (s authSetting[T]) GetKey() string              { return s.key }
func (s authSetting[T]) GetName() string             { return s.name }
func (s authSetting[T]) GetDescription() string      { return s.description }
func (s authSetting[T]) GetNamespace() string        { return STATION_NAMESPACE }
func (s authSetting[T]) GetType() action.SettingType { return s.kind }
func (s authSetting[T]) GetDefaultValue() any        { return s.initial }
func (s authSetting[T]) IsRequired() bool            { return s.kind != action.String }
func (s authSetting[T]) GetVersion() int             { return 0 }
func (s authSetting[T]) GetOptions() map[string]any  { return nil }

func (s authSetting[T]) Init(ctx context.Context, h *action.Handler) error {
	_, err := h.SettingsInit(ctx, s.GetNamespace(), s.key, s.kind, s.GetVersion(), s.initial)
	return err
}

func (s authSetting[T]) Set(ctx context.Context, h *action.Handler, value any) error {
	v, err := s.parse(value)
	if err != nil {
		return err
	}
	return h.SettingsSet(ctx, s.GetNamespace(), s.key, s.kind, s.GetVersion(), v)
}

func (s authSetting[T]) Get(ctx context.Context, h *action.Handler) (any, error) {
	v, _, _, err := h.SettingsGet(ctx, s.GetNamespace(), s.key)
	if err != nil {
		return nil, err
	}
	return s.parse(v)
}

func (s authSetting[T]) Restore(ctx context.Context, h *action.Handler) error {
	return s.Set(ctx, h, s.initial)
}

func (s authSetting[T]) Value(ctx context.Context, h *action.Handler) T {
	if h != nil {
		if v, err := s.Get(ctx, h); err == nil {
			return v.(T)
		}
	}
	return s.initial
}
