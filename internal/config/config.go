package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ConnectionConfig represents a saved connection (SSH, Database, Docker)
type ConnectionConfig struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Host     string            `json:"host"`
	Port     int               `json:"port"`
	User     string            `json:"user"`
	AuthType string            `json:"auth_type"` // "password" or "key"
	KeyPath  string            `json:"key_path,omitempty"`
	Tags     []string          `json:"tags,omitempty"`
	Metadata map[string]string `json:"metadata,omitempty"`
	Type     string            `json:"type,omitempty"` // "ssh", "database", "docker", "tunnel"

	// TunnelRules 仅隧道连接使用，其他类型留空。
	TunnelRules []TunnelRule `json:"tunnel_rules,omitempty"`

	// TunnelPassword 是运行时使用的内存凭据，不落盘、不参与序列化。
	TunnelPassword string `json:"-"`
}

// AppConfig represents application configuration
type AppConfig struct {
	Connections []ConnectionConfig `json:"connections"`
	Settings    AppSettings        `json:"settings"`
}

// AppSettings represents application settings
type AppSettings struct {
	Theme                  string `json:"theme"`
	ThemeMode              string `json:"theme_mode"`
	UseSystemTheme         bool   `json:"use_system_theme"`
	AccentColor            string `json:"accent_color"`
	WorkspaceStyle         string `json:"workspace_style"`
	AmbientEffects         bool   `json:"ambient_effects"`
	TerminalTransparency   int    `json:"terminal_transparency"`
	TerminalBlur           int    `json:"terminal_blur"`
	PanelTransparency      int    `json:"panel_transparency"`
	PanelBlur              int    `json:"panel_blur"`
	FontFamily             string `json:"font_family"`
	FontSize               int    `json:"font_size"`
	TerminalTheme          string `json:"terminal_theme"`
	TerminalFontFamily     string `json:"terminal_font_family"`
	TerminalFontSize       int    `json:"terminal_font_size"`
	CompactMode            bool   `json:"compact_mode"`
	ReducedMotion          bool   `json:"reduced_motion"`
	SidebarWidth           int    `json:"sidebar_width"`
	BackgroundImageEnabled bool   `json:"background_image_enabled"`
	BackgroundImagePath    string `json:"background_image_path"`
	BackgroundImageFit     string `json:"background_image_fit"`
	BackgroundImageOpacity int    `json:"background_image_opacity"`
	JDBCRuntimeMode        string `json:"jdbc_runtime_mode"`
	JDBCSystemJavaPath     string `json:"jdbc_system_java_path"`

	CopilotProvider           string            `json:"copilot_provider"`
	CopilotBaseURL            string            `json:"copilot_base_url"`
	CopilotModel              string            `json:"copilot_model"`
	CopilotProviders          []CopilotProvider `json:"copilot_providers"`
	CopilotActiveModelID      string            `json:"copilot_active_model_id"`
	CopilotMaxToolRounds      int               `json:"copilot_max_tool_rounds"`
	CopilotMaxToolResultChars int               `json:"copilot_max_tool_result_chars"`

	// Monitor panel settings
	MonitorCollapsed       bool `json:"monitor_collapsed"`
	MonitorWidth           int  `json:"monitor_width"`
	MonitorRefreshInterval int  `json:"monitor_refresh_interval"` // seconds

	// File manager settings
	FileManagerCollapsed     bool                           `json:"file_manager_collapsed"`
	FileManagerWidth         int                            `json:"file_manager_width"`
	FileManagerShowHidden    bool                           `json:"file_manager_show_hidden"`
	FileManagerSortBy        string                         `json:"file_manager_sort_by"`
	FileManagerSortOrder     string                         `json:"file_manager_sort_order"`
	FileManagerPerConnection map[string]FileManagerSettings `json:"file_manager_per_connection,omitempty"`

	// Session log settings
	SessionLogEnabled       bool `json:"session_log_enabled"`
	SessionLogRetentionDays int  `json:"session_log_retention_days"`
	SessionLogRedactEnabled bool `json:"session_log_redact_enabled"`

	// 内置命令库只在点击时展开，旧配置默认显示入口，与历史命令补全分开。
	HideOpsCommands bool `json:"hide_ops_commands"`

	// Command suggest settings
	CommandSuggestEnabled   bool `json:"command_suggest_enabled"`
	CommandSuggestLimit     int  `json:"command_suggest_limit"`
	CommandSuggestTabAccept bool `json:"command_suggest_tab_accept"`

	// Asset status wall settings（PC 状态墙探活与指标采样）
	AssetWallEnabled              bool `json:"asset_wall_enabled"`
	AssetWallProbeIntervalSeconds int  `json:"asset_wall_probe_interval_seconds"`
	AssetWallMetricsEnabled       bool `json:"asset_wall_metrics_enabled"`
}

// FileManagerSettings stores file manager configuration per connection
type FileManagerSettings struct {
	DirectoryTracking bool     `json:"directory_tracking"` // Enable terminal → FM sync
	HistoryEnabled    bool     `json:"history_enabled"`    // Enable history tracking
	HistoryLimit      int      `json:"history_limit"`      // Max history entries
	History           []string `json:"history"`            // History path list
	Favorites         []string `json:"favorites"`          // Explicitly favorited paths
}

// DefaultSettings returns default application settings
func DefaultSettings() AppSettings {
	return AppSettings{
		Theme:                  "dark",
		ThemeMode:              "dark",
		UseSystemTheme:         false,
		AccentColor:            "teal",
		WorkspaceStyle:         "classic",
		TerminalTransparency:   24,
		TerminalBlur:           8,
		PanelTransparency:      16,
		PanelBlur:              10,
		FontFamily:             "\"SF Pro Text\", \"Inter\", \"Avenir Next\", \"Segoe UI\", \"PingFang SC\", \"Hiragino Sans GB\", \"Microsoft YaHei\", sans-serif",
		FontSize:               14,
		TerminalTheme:          "dark",
		TerminalFontFamily:     "\"JetBrains Mono\", Menlo, Monaco, \"Courier New\", monospace",
		TerminalFontSize:       14,
		CompactMode:            false,
		ReducedMotion:          false,
		SidebarWidth:           260,
		BackgroundImageEnabled: false,
		BackgroundImagePath:    "",
		BackgroundImageFit:     "cover",
		BackgroundImageOpacity: 35,
		MonitorCollapsed:       true,
		MonitorWidth:           350,
		MonitorRefreshInterval: 2,
		FileManagerCollapsed:   true,
		FileManagerWidth:       400,
		FileManagerShowHidden:  false,
		FileManagerSortBy:      "name",
		FileManagerSortOrder:   "asc",
		CopilotProvider:        "openai_compatible",
		CopilotMaxToolRounds:   4, CopilotMaxToolResultChars: 8000,
		SessionLogEnabled:             true,
		SessionLogRetentionDays:       30,
		SessionLogRedactEnabled:       true,
		CommandSuggestEnabled:         true,
		CommandSuggestLimit:           8,
		AssetWallEnabled:              true,
		AssetWallProbeIntervalSeconds: 15,
		AssetWallMetricsEnabled:       true,
	}
}

// DefaultFileManagerSettings returns default file manager settings for a connection
func DefaultFileManagerSettings() FileManagerSettings {
	return FileManagerSettings{
		DirectoryTracking: true,
		HistoryEnabled:    true,
		HistoryLimit:      5,
		History:           []string{},
		Favorites:         []string{},
	}
}

// NewFallbackConfigManager creates a non-persistent in-memory config manager
// used when the disk-based config manager cannot be initialized
func NewFallbackConfigManager() *ConfigManager {
	return &ConfigManager{
		configPath: "",
		config: &AppConfig{
			Connections: []ConnectionConfig{},
			Settings:    DefaultSettings(),
		},
	}
}

// ConfigManager manages application configuration
type ConfigManager struct {
	configPath string
	config     *AppConfig
}

// NewConfigManager creates a new configuration manager
func NewConfigManager() (*ConfigManager, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("failed to get home directory: %w", err)
	}

	configDir := filepath.Join(homeDir, ".ahasshtools")
	if err := os.MkdirAll(configDir, 0700); err != nil {
		return nil, fmt.Errorf("failed to create config directory: %w", err)
	}

	configPath := filepath.Join(configDir, "config.json")

	cm := &ConfigManager{
		configPath: configPath,
		config: &AppConfig{
			Connections: []ConnectionConfig{},
			Settings:    DefaultSettings(),
		},
	}

	// Load existing config if available
	if _, err := os.Stat(configPath); err == nil {
		if err := cm.Load(); err != nil {
			return nil, fmt.Errorf("failed to load config: %w", err)
		}
	}

	return cm, nil
}

// Load loads configuration from disk
func (cm *ConfigManager) Load() error {
	data, err := os.ReadFile(cm.configPath)
	if err != nil {
		return fmt.Errorf("failed to read config file: %w", err)
	}

	if err := json.Unmarshal(data, cm.config); err != nil {
		return fmt.Errorf("failed to parse config: %w", err)
	}
	if migrated, changed := MigrateLegacyCopilotSettings(cm.config.Settings); changed {
		cm.config.Settings = migrated
		return cm.Save()
	}

	return nil
}

// Save saves configuration to disk
func (cm *ConfigManager) Save() error {
	if cm.configPath == "" {
		return nil
	}

	data, err := json.MarshalIndent(cm.config, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	if err := os.WriteFile(cm.configPath, data, 0600); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	return nil
}

// GetConfig returns the current configuration
func (cm *ConfigManager) GetConfig() *AppConfig {
	return cm.config
}

// AddConnection adds a new connection configuration
func (cm *ConfigManager) AddConnection(conn ConnectionConfig) error {
	cm.config.Connections = append(cm.config.Connections, conn)
	return cm.Save()
}

// GetConnection retrieves a single connection configuration by ID
func (cm *ConfigManager) GetConnection(id string) (ConnectionConfig, error) {
	for _, conn := range cm.config.Connections {
		if conn.ID == id {
			return conn, nil
		}
	}
	return ConnectionConfig{}, fmt.Errorf("connection not found: %s", id)
}

// RemoveConnection removes a connection by ID
func (cm *ConfigManager) RemoveConnection(id string) error {
	for i, conn := range cm.config.Connections {
		if conn.ID == id {
			cm.config.Connections = append(cm.config.Connections[:i], cm.config.Connections[i+1:]...)
			return cm.Save()
		}
	}
	return fmt.Errorf("connection not found: %s", id)
}

// UpdateConnection updates an existing connection
func (cm *ConfigManager) UpdateConnection(conn ConnectionConfig) error {
	for i, c := range cm.config.Connections {
		if c.ID == conn.ID {
			cm.config.Connections[i] = conn
			return cm.Save()
		}
	}
	return fmt.Errorf("connection not found: %s", conn.ID)
}

// GetSettings returns the current application settings
func (cm *ConfigManager) GetSettings() AppSettings {
	return cm.config.Settings
}

func (cm *ConfigManager) UpdateJDBCRuntimeSettings(mode, javaPath string) error {
	mode = strings.TrimSpace(mode)
	javaPath = strings.TrimSpace(javaPath)
	if mode != "" && mode != "managed" && mode != "system" {
		return fmt.Errorf("不支持的 JDBC 运行时模式: %s", mode)
	}
	if mode == "system" && javaPath == "" {
		return fmt.Errorf("系统 Java 路径不能为空")
	}

	previousMode := cm.config.Settings.JDBCRuntimeMode
	previousPath := cm.config.Settings.JDBCSystemJavaPath
	cm.config.Settings.JDBCRuntimeMode = mode
	cm.config.Settings.JDBCSystemJavaPath = javaPath
	if err := cm.Save(); err != nil {
		cm.config.Settings.JDBCRuntimeMode = previousMode
		cm.config.Settings.JDBCSystemJavaPath = previousPath
		return err
	}
	return nil
}

// Wails 将前端数字解码成 float64，内部调用也可直接传 int。零值表示关闭。
func glassSetting(value any, previous, limit int) int {
	switch n := value.(type) {
	case int:
		return min(limit, max(0, n))
	case float64:
		return int(min(float64(limit), max(0, n)))
	default:
		return previous
	}
}

// UpdateSettings updates application settings (partial update)
func (cm *ConfigManager) UpdateSettings(updates map[string]interface{}) error {
	if theme, ok := updates["theme"].(string); ok {
		cm.config.Settings.Theme = theme
	}
	if themeMode, ok := updates["theme_mode"].(string); ok {
		cm.config.Settings.ThemeMode = themeMode
	}
	if useSystemTheme, ok := updates["use_system_theme"].(bool); ok {
		cm.config.Settings.UseSystemTheme = useSystemTheme
	}
	if accentColor, ok := updates["accent_color"].(string); ok {
		cm.config.Settings.AccentColor = accentColor
	}
	if style, ok := updates["workspace_style"].(string); ok {
		switch style {
		case "classic", "aurora", "alpine", "blueprint", "sunset":
			cm.config.Settings.WorkspaceStyle = style
		default:
			cm.config.Settings.WorkspaceStyle = "classic"
		}
	}
	if effects, ok := updates["ambient_effects"].(bool); ok {
		cm.config.Settings.AmbientEffects = effects
	}
	s := &cm.config.Settings
	s.TerminalTransparency = glassSetting(updates["terminal_transparency"], s.TerminalTransparency, 100)
	s.TerminalBlur = glassSetting(updates["terminal_blur"], s.TerminalBlur, 32)
	s.PanelTransparency = glassSetting(updates["panel_transparency"], s.PanelTransparency, 100)
	s.PanelBlur = glassSetting(updates["panel_blur"], s.PanelBlur, 32)
	if sidebarWidth, ok := updates["sidebar_width"].(float64); ok {
		cm.config.Settings.SidebarWidth = int(sidebarWidth)
	}
	if fontFamily, ok := updates["font_family"].(string); ok {
		cm.config.Settings.FontFamily = fontFamily
	}
	if fontSize, ok := updates["font_size"].(float64); ok {
		cm.config.Settings.FontSize = int(fontSize)
	}
	if fontSize, ok := updates["font_size"].(string); ok {
		if parsed, err := strconv.Atoi(fontSize); err == nil {
			cm.config.Settings.FontSize = parsed
		}
	}
	if terminalTheme, ok := updates["terminal_theme"].(string); ok {
		cm.config.Settings.TerminalTheme = terminalTheme
	}
	if terminalFontFamily, ok := updates["terminal_font_family"].(string); ok {
		cm.config.Settings.TerminalFontFamily = terminalFontFamily
	}
	if terminalFontSize, ok := updates["terminal_font_size"].(float64); ok {
		cm.config.Settings.TerminalFontSize = int(terminalFontSize)
	}
	if terminalFontSize, ok := updates["terminal_font_size"].(string); ok {
		if parsed, err := strconv.Atoi(terminalFontSize); err == nil {
			cm.config.Settings.TerminalFontSize = parsed
		}
	}
	if compactMode, ok := updates["compact_mode"].(bool); ok {
		cm.config.Settings.CompactMode = compactMode
	}
	if reducedMotion, ok := updates["reduced_motion"].(bool); ok {
		cm.config.Settings.ReducedMotion = reducedMotion
	}
	if backgroundImageEnabled, ok := updates["background_image_enabled"].(bool); ok {
		cm.config.Settings.BackgroundImageEnabled = backgroundImageEnabled
	}
	if backgroundImagePath, ok := updates["background_image_path"].(string); ok {
		cm.config.Settings.BackgroundImagePath = backgroundImagePath
	}
	if backgroundImageFit, ok := updates["background_image_fit"].(string); ok {
		cm.config.Settings.BackgroundImageFit = backgroundImageFit
	}
	if backgroundImageOpacity, ok := updates["background_image_opacity"].(float64); ok {
		cm.config.Settings.BackgroundImageOpacity = int(backgroundImageOpacity)
	}
	if backgroundImageOpacity, ok := updates["background_image_opacity"].(int); ok {
		cm.config.Settings.BackgroundImageOpacity = backgroundImageOpacity
	}

	// Monitor panel settings
	if monitorCollapsed, ok := updates["monitor_collapsed"].(bool); ok {
		cm.config.Settings.MonitorCollapsed = monitorCollapsed
	}
	if monitorWidth, ok := updates["monitor_width"].(float64); ok {
		cm.config.Settings.MonitorWidth = int(monitorWidth)
	}
	if monitorRefreshInterval, ok := updates["monitor_refresh_interval"].(float64); ok {
		cm.config.Settings.MonitorRefreshInterval = int(monitorRefreshInterval)
	}

	// File manager settings
	if fileManagerCollapsed, ok := updates["file_manager_collapsed"].(bool); ok {
		cm.config.Settings.FileManagerCollapsed = fileManagerCollapsed
	}
	if fileManagerWidth, ok := updates["file_manager_width"].(float64); ok {
		cm.config.Settings.FileManagerWidth = int(fileManagerWidth)
	}
	if fileManagerShowHidden, ok := updates["file_manager_show_hidden"].(bool); ok {
		cm.config.Settings.FileManagerShowHidden = fileManagerShowHidden
	}
	if fileManagerSortBy, ok := updates["file_manager_sort_by"].(string); ok {
		cm.config.Settings.FileManagerSortBy = fileManagerSortBy
	}
	if fileManagerSortOrder, ok := updates["file_manager_sort_order"].(string); ok {
		cm.config.Settings.FileManagerSortOrder = fileManagerSortOrder
	}

	if copilotProvider, ok := updates["copilot_provider"].(string); ok {
		cm.config.Settings.CopilotProvider = copilotProvider
	}
	if copilotBaseURL, ok := updates["copilot_base_url"].(string); ok {
		cm.config.Settings.CopilotBaseURL = copilotBaseURL
	}
	if copilotModel, ok := updates["copilot_model"].(string); ok {
		cm.config.Settings.CopilotModel = copilotModel
	}
	providersUpdated := false
	if raw, ok := updates["copilot_providers"]; ok {
		providers, err := ParseCopilotProviders(raw)
		if err != nil {
			return fmt.Errorf("invalid copilot_providers: %w", err)
		}
		cm.config.Settings.CopilotProviders = providers
		providersUpdated = true
	}
	if activeModelID, ok := updates["copilot_active_model_id"].(string); ok {
		cm.config.Settings.CopilotActiveModelID = strings.TrimSpace(activeModelID)
	}
	if !providersUpdated {
		if migrated, changed := MigrateLegacyCopilotSettings(cm.config.Settings); changed {
			cm.config.Settings = migrated
		}
	} else if len(cm.config.Settings.CopilotProviders) == 0 {
		cm.config.Settings.CopilotActiveModelID = ""
		cm.config.Settings.CopilotBaseURL = ""
		cm.config.Settings.CopilotModel = ""
	}
	if len(cm.config.Settings.CopilotProviders) > 0 {
		SyncLegacyCopilotFields(&cm.config.Settings)
	}
	if v, ok := updates["copilot_max_tool_rounds"].(float64); ok {
		cm.config.Settings.CopilotMaxToolRounds = int(v)
	}
	if v, ok := updates["copilot_max_tool_result_chars"].(float64); ok {
		cm.config.Settings.CopilotMaxToolResultChars = int(v)
	}

	if sessionLogEnabled, ok := updates["session_log_enabled"].(bool); ok {
		cm.config.Settings.SessionLogEnabled = sessionLogEnabled
	}
	if sessionLogRetentionDays, ok := updates["session_log_retention_days"].(float64); ok {
		cm.config.Settings.SessionLogRetentionDays = int(sessionLogRetentionDays)
	}
	if sessionLogRedactEnabled, ok := updates["session_log_redact_enabled"].(bool); ok {
		cm.config.Settings.SessionLogRedactEnabled = sessionLogRedactEnabled
	}
	if hide, ok := updates["hide_ops_commands"].(bool); ok {
		cm.config.Settings.HideOpsCommands = hide
	}
	if commandSuggestEnabled, ok := updates["command_suggest_enabled"].(bool); ok {
		cm.config.Settings.CommandSuggestEnabled = commandSuggestEnabled
	}
	if commandSuggestLimit, ok := updates["command_suggest_limit"].(float64); ok {
		cm.config.Settings.CommandSuggestLimit = int(commandSuggestLimit)
	}
	if commandSuggestTabAccept, ok := updates["command_suggest_tab_accept"].(bool); ok {
		cm.config.Settings.CommandSuggestTabAccept = commandSuggestTabAccept
	}
	if assetWallEnabled, ok := updates["asset_wall_enabled"].(bool); ok {
		cm.config.Settings.AssetWallEnabled = assetWallEnabled
	}
	if assetWallInterval, ok := updates["asset_wall_probe_interval_seconds"].(float64); ok {
		seconds := int(assetWallInterval)
		if seconds < 5 {
			seconds = 5
		}
		if seconds > 300 {
			seconds = 300
		}
		cm.config.Settings.AssetWallProbeIntervalSeconds = seconds
	}
	if assetWallMetricsEnabled, ok := updates["asset_wall_metrics_enabled"].(bool); ok {
		cm.config.Settings.AssetWallMetricsEnabled = assetWallMetricsEnabled
	}

	// File manager per-connection settings
	if connID, ok := updates["connection_id"].(string); ok {
		if fmSettings, ok := updates["file_manager_settings"].(map[string]interface{}); ok {
			if cm.config.Settings.FileManagerPerConnection == nil {
				cm.config.Settings.FileManagerPerConnection = make(map[string]FileManagerSettings)
			}

			settings := cm.config.Settings.FileManagerPerConnection[connID]

			if directoryTracking, ok := fmSettings["directory_tracking"].(bool); ok {
				settings.DirectoryTracking = directoryTracking
			}
			if historyEnabled, ok := fmSettings["history_enabled"].(bool); ok {
				settings.HistoryEnabled = historyEnabled
			}
			if historyLimit, ok := fmSettings["history_limit"].(float64); ok {
				settings.HistoryLimit = int(historyLimit)
			}
			if history, ok := fmSettings["history"].([]interface{}); ok {
				settings.History = stringListFromSettings(history)
			}
			if favorites, ok := fmSettings["favorites"].([]interface{}); ok {
				settings.Favorites = stringListFromSettings(favorites)
			}

			cm.config.Settings.FileManagerPerConnection[connID] = settings
		}
	}

	return cm.Save()
}

func stringListFromSettings(values []interface{}) []string {
	list := []string{}
	for _, value := range values {
		if text, ok := value.(string); ok {
			list = append(list, text)
		}
	}
	return list
}

// GetFileManagerSettings returns file manager settings for a specific connection
func (cm *ConfigManager) GetFileManagerSettings(connectionId string) FileManagerSettings {
	if cm.config.Settings.FileManagerPerConnection != nil {
		if settings, exists := cm.config.Settings.FileManagerPerConnection[connectionId]; exists {
			return settings
		}
	}
	return DefaultFileManagerSettings()
}
