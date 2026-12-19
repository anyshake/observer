package watchcat

import (
	"context"
	"errors"
	"fmt"

	"github.com/anyshake/observer/config"
	"github.com/anyshake/observer/internal/dao/action"
)

type watchCatConfigReconnectTimeoutImpl struct{}

func (s *watchCatConfigReconnectTimeoutImpl) GetName() string             { return "Reconnect Timeout" }
func (s *watchCatConfigReconnectTimeoutImpl) GetNamespace() string        { return ID }
func (s *watchCatConfigReconnectTimeoutImpl) GetKey() string              { return "reconnect_timeout" }
func (s *watchCatConfigReconnectTimeoutImpl) GetType() action.SettingType { return action.Int }
func (s *watchCatConfigReconnectTimeoutImpl) IsRequired() bool            { return true }
func (s *watchCatConfigReconnectTimeoutImpl) GetVersion() int             { return 0 }
func (s *watchCatConfigReconnectTimeoutImpl) GetOptions() map[string]any  { return nil }
func (s *watchCatConfigReconnectTimeoutImpl) GetDefaultValue() any {
	return WATCHCAT_RECONNECT_TIMEOUT_DEFAULT
}
func (s *watchCatConfigReconnectTimeoutImpl) GetDescription() string {
	return fmt.Sprintf(
		"Number of seconds to retry the hardware driver (serial or TCP) every second after the connection is lost before shutting down, range %d-%d.",
		WATCHCAT_RECONNECT_TIMEOUT_MIN,
		WATCHCAT_RECONNECT_TIMEOUT_MAX,
	)
}
func (s *watchCatConfigReconnectTimeoutImpl) Init(ctx context.Context, handler *action.Handler) error {
	if _, err := handler.SettingsInit(ctx, s.GetNamespace(), s.GetKey(), s.GetType(), s.GetVersion(), s.GetDefaultValue()); err != nil {
		return fmt.Errorf("failed to set default watchcat reconnect timeout: %w", err)
	}
	return nil
}
func (s *watchCatConfigReconnectTimeoutImpl) Set(ctx context.Context, handler *action.Handler, newVal any) error {
	reconnectTimeout, err := config.GetConfigValInt64(newVal)
	if err != nil {
		return err
	}
	if floatVal, ok := newVal.(float64); ok && floatVal != float64(reconnectTimeout) {
		return errors.New("reconnect timeout must be an integer")
	}
	if reconnectTimeout < WATCHCAT_RECONNECT_TIMEOUT_MIN || reconnectTimeout > WATCHCAT_RECONNECT_TIMEOUT_MAX {
		return fmt.Errorf("reconnect timeout must be between %d and %d seconds", WATCHCAT_RECONNECT_TIMEOUT_MIN, WATCHCAT_RECONNECT_TIMEOUT_MAX)
	}
	if err := handler.SettingsSet(ctx, s.GetNamespace(), s.GetKey(), s.GetType(), s.GetVersion(), reconnectTimeout); err != nil {
		return fmt.Errorf("failed to set watchcat reconnect timeout: %w", err)
	}
	return nil
}
func (s *watchCatConfigReconnectTimeoutImpl) Get(ctx context.Context, handler *action.Handler) (any, error) {
	val, _, _, err := handler.SettingsGet(ctx, s.GetNamespace(), s.GetKey())
	if err != nil {
		return nil, fmt.Errorf("failed to get watchcat reconnect timeout: %w", err)
	}
	reconnectTimeout, ok := val.(int64)
	if !ok {
		return nil, errors.New("integer expected")
	}
	if reconnectTimeout < WATCHCAT_RECONNECT_TIMEOUT_MIN || reconnectTimeout > WATCHCAT_RECONNECT_TIMEOUT_MAX {
		return nil, fmt.Errorf("reconnect timeout must be between %d and %d seconds", WATCHCAT_RECONNECT_TIMEOUT_MIN, WATCHCAT_RECONNECT_TIMEOUT_MAX)
	}
	return int(reconnectTimeout), nil
}
func (s *watchCatConfigReconnectTimeoutImpl) Restore(ctx context.Context, handler *action.Handler) error {
	if err := handler.SettingsSet(ctx, s.GetNamespace(), s.GetKey(), s.GetType(), s.GetVersion(), s.GetDefaultValue()); err != nil {
		return fmt.Errorf("failed to reset watchcat reconnect timeout: %w", err)
	}
	return nil
}

func (s *WatchCatServiceImpl) GetConfigConstraint() []config.IConstraint {
	return []config.IConstraint{
		&watchCatConfigReconnectTimeoutImpl{},
	}
}
