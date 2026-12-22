// Package model defines GORM model structs for all database tables,
// providing a single source of truth for the schema that works
// transparently with both SQLite and PostgreSQL.
package model

import "database/sql"

// ─── Core Business Tables ────────────────────────────────────────────

// User maps to the "user" table. PostgreSQL treats "user" as a reserved
// word, so TableName() is required for correct quoting.
type User struct {
	DisplayOrder      int64         `gorm:"not null;default:0"`
	ID                int64         `gorm:"primaryKey;autoIncrement"`
	User              string        `gorm:"column:user;type:varchar(100);not null"`
	Pwd               string        `gorm:"type:varchar(100);not null"`
	RoleID            int           `gorm:"column:role_id;not null"`
	ExpTime           int64         `gorm:"column:exp_time;not null"`
	Flow              int64         `gorm:"not null"`
	FlowMiB           int64         `gorm:"column:flow_mib;not null;default:0"`
	InFlow            int64         `gorm:"column:in_flow;not null;default:0"`
	OutFlow           int64         `gorm:"column:out_flow;not null;default:0"`
	FlowResetTime     int64         `gorm:"column:flow_reset_time;not null"`
	Num               int           `gorm:"not null"`
	CreatedTime       int64         `gorm:"column:created_time;not null"`
	UpdatedTime       sql.NullInt64 `gorm:"column:updated_time"`
	Status            int           `gorm:"not null"`
	PasswordChangedAt int64         `gorm:"column:password_changed_at;not null;default:0"`
	MaxConn           int           `gorm:"column:max_conn;not null;default:0"`
}

func (User) TableName() string { return "user" }

// Forward maps to the "forward" table.
type Forward struct {
	ID                   int64         `gorm:"primaryKey;autoIncrement"`
	UserID               int64         `gorm:"column:user_id;not null"`
	UserName             string        `gorm:"column:user_name;type:varchar(100);not null"`
	Name                 string        `gorm:"type:varchar(100);not null"`
	TunnelID             int64         `gorm:"column:tunnel_id;not null"`
	PageGroupID          int64         `gorm:"column:page_group_id;not null;default:0;index"`
	Protocol             string        `gorm:"type:varchar(20);not null;default:'tcp+udp'"`
	RemoteAddr           string        `gorm:"column:remote_addr;type:text;not null"`
	Strategy             string        `gorm:"type:varchar(100);not null;default:'fifo'"`
	InFlow               int64         `gorm:"not null;default:0"`
	OutFlow              int64         `gorm:"column:out_flow;not null;default:0"`
	TrafficResetAt       int64         `gorm:"column:traffic_reset_at;not null;default:0" json:"trafficResetAt"`
	TrafficLimitBytes    int64         `gorm:"column:traffic_limit_bytes;not null;default:0" json:"trafficLimitBytes"`
	LimitPaused          int           `gorm:"column:limit_paused;not null;default:0" json:"limitPaused"`
	CreatedTime          int64         `gorm:"column:created_time;not null"`
	UpdatedTime          int64         `gorm:"column:updated_time;not null"`
	Status               int           `gorm:"not null"`
	Inx                  int           `gorm:"not null;default:0"`
	SpeedID              sql.NullInt64 `gorm:"column:speed_id"`
	MaxConn              int           `gorm:"column:max_conn;not null;default:0"`
	IPMaxConn            int           `gorm:"column:ip_max_conn;not null;default:0"`
	IPSpeedID            sql.NullInt64 `gorm:"column:ip_speed_id"`
	ProxyProtocol        int           `gorm:"column:proxy_protocol;not null;default:0"`
	ProxyProtocolReceive int           `gorm:"column:proxy_protocol_receive;not null;default:0"`
	ProxyProtocolSend    int           `gorm:"column:proxy_protocol_send;not null;default:0"`
}

func (Forward) TableName() string { return "forward" }

type ForwardPort struct {
	ID        int64          `gorm:"primaryKey;autoIncrement"`
	ForwardID int64          `gorm:"column:forward_id;not null"`
	NodeID    int64          `gorm:"column:node_id;not null"`
	Port      int            `gorm:"not null"`
	InIP      sql.NullString `gorm:"column:in_ip;type:text"`
}

func (ForwardPort) TableName() string { return "forward_port" }

// ForwardPageGroup is presentation metadata for direct and tunnel-backed
// Forward pages. Runtime placement remains derived from ForwardPort/Tunnel.
type ForwardPageGroup struct {
	ID          int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	Kind        string `gorm:"type:varchar(20);not null;uniqueIndex:idx_forward_page_group_identity" json:"kind"`
	Name        string `gorm:"type:varchar(100);not null" json:"name"`
	EntryNodeID int64  `gorm:"column:entry_node_id;not null;default:0;uniqueIndex:idx_forward_page_group_identity;index" json:"entryNodeId"`
	TunnelID    int64  `gorm:"column:tunnel_id;not null;default:0;uniqueIndex:idx_forward_page_group_identity;index" json:"tunnelId"`
	Protocol    string `gorm:"column:protocol;type:varchar(20);not null;default:'';uniqueIndex:idx_forward_page_group_identity" json:"protocol"`
	CreatedTime int64  `gorm:"column:created_time;not null" json:"createdTime"`
	UpdatedTime int64  `gorm:"column:updated_time;not null" json:"updatedTime"`
}

func (ForwardPageGroup) TableName() string { return "forward_page_group" }

type Node struct {
	ID                      int64          `gorm:"primaryKey;autoIncrement"`
	Name                    string         `gorm:"type:varchar(100);not null"`
	Remark                  sql.NullString `gorm:"column:remark;type:text"`
	ExpiryTime              sql.NullInt64  `gorm:"column:expiry_time"`
	RenewalCycle            sql.NullString `gorm:"column:renewal_cycle;type:varchar(20)"`
	Secret                  string         `gorm:"type:varchar(100);not null"`
	ServerIP                string         `gorm:"column:server_ip;type:varchar(100);not null"`
	ServerIPV4              sql.NullString `gorm:"column:server_ip_v4;type:varchar(100)"`
	ServerIPV6              sql.NullString `gorm:"column:server_ip_v6;type:varchar(100)"`
	ExtraIPs                sql.NullString `gorm:"column:extra_ips;type:text"`
	Port                    string         `gorm:"type:text;not null"`
	InterfaceName           sql.NullString `gorm:"column:interface_name;type:varchar(200)"`
	Version                 sql.NullString `gorm:"type:varchar(100)"`
	HTTP                    int            `gorm:"column:http;not null;default:0"`
	TLS                     int            `gorm:"column:tls;not null;default:0"`
	Socks                   int            `gorm:"not null;default:0"`
	CreatedTime             int64          `gorm:"column:created_time;not null"`
	UpdatedTime             sql.NullInt64  `gorm:"column:updated_time"`
	Status                  int            `gorm:"not null"`
	TCPListenAddr           string         `gorm:"column:tcp_listen_addr;type:varchar(100);not null;default:'[::]'"`
	UDPListenAddr           string         `gorm:"column:udp_listen_addr;type:varchar(100);not null;default:'[::]'"`
	Inx                     int            `gorm:"not null;default:0"`
	IsRemote                int            `gorm:"column:is_remote;default:0"`
	ForwardMode             string         `gorm:"column:forward_mode;type:varchar(20);not null;default:'agent'"`
	Role                    string         `gorm:"column:role;type:varchar(20);not null;default:''"`
	RemoteURL               sql.NullString `gorm:"column:remote_url;type:text"`
	RemoteToken             sql.NullString `gorm:"column:remote_token;type:text"`
	RemoteConfig            sql.NullString `gorm:"column:remote_config;type:text"`
	ExpiryReminderDismissed int            `gorm:"column:expiry_reminder_dismissed;not null;default:0"`
	SpeedtestPort           int            `gorm:"column:speedtest_port;not null;default:0"`
	EgressIP                string         `gorm:"column:egress_ip;type:varchar(100);not null;default:''"`
}

func (Node) TableName() string { return "node" }

// NodeLiveness is the durable transport timeline for one Agent identity.
// Generation prevents a superseded WebSocket from marking a newer session
// offline after reconnect.
type NodeLiveness struct {
	NodeID         int64  `gorm:"column:node_id;primaryKey" json:"nodeId"`
	State          string `gorm:"type:varchar(20);not null;default:'connecting'" json:"state"`
	Generation     int64  `gorm:"not null;default:0" json:"generation"`
	LastHeartbeat  int64  `gorm:"column:last_heartbeat;not null;default:0" json:"lastHeartbeat"`
	LastOnline     int64  `gorm:"column:last_online;not null;default:0" json:"lastOnline"`
	LastOffline    int64  `gorm:"column:last_offline;not null;default:0" json:"lastOffline"`
	LastErrorTime  int64  `gorm:"column:last_error_time;not null;default:0" json:"lastErrorTime"`
	LastError      string `gorm:"column:last_error;type:text;not null;default:''" json:"lastError"`
	ConnectedSince int64  `gorm:"column:connected_since;not null;default:0" json:"connectedSince"`
	RuntimeState   string `gorm:"column:runtime_state;type:varchar(20);not null;default:'unverified'" json:"runtimeState"`
	CreatedTime    int64  `gorm:"column:created_time;not null" json:"createdTime"`
	UpdatedTime    int64  `gorm:"column:updated_time;not null" json:"updatedTime"`
}

func (NodeLiveness) TableName() string { return "node_liveness" }

type NodeSSHConfig struct {
	ID          int64          `gorm:"primaryKey;autoIncrement"`
	NodeID      int64          `gorm:"column:node_id;not null;uniqueIndex"`
	Host        string         `gorm:"type:varchar(255);not null"`
	Port        int            `gorm:"not null;default:22"`
	Username    string         `gorm:"type:varchar(100);not null"`
	AuthType    string         `gorm:"column:auth_type;type:varchar(20);not null"`
	Password    sql.NullString `gorm:"type:text"`
	PrivateKey  sql.NullString `gorm:"column:private_key;type:text"`
	Passphrase  sql.NullString `gorm:"type:text"`
	SudoMode    string         `gorm:"column:sudo_mode;type:varchar(20);not null;default:'none'"`
	CreatedTime int64          `gorm:"column:created_time;not null"`
	UpdatedTime int64          `gorm:"column:updated_time;not null"`
}

func (NodeSSHConfig) TableName() string { return "node_ssh_config" }

type NftRuleBinding struct {
	ID          int64  `gorm:"primaryKey;autoIncrement"`
	ForwardID   int64  `gorm:"column:forward_id;not null;uniqueIndex:idx_nft_rule_binding_forward_node;index"`
	NodeID      int64  `gorm:"column:node_id;not null;uniqueIndex:idx_nft_rule_binding_forward_node;index"`
	InPort      int    `gorm:"column:in_port;not null"`
	Protocols   string `gorm:"type:varchar(20);not null;default:'tcp,udp'"`
	TargetAddr  string `gorm:"column:target_addr;type:text;not null"`
	BindIP      string `gorm:"column:bind_ip;type:text;not null;default:''"`
	RuleHash    string `gorm:"column:rule_hash;type:varchar(128);not null;default:''"`
	Status      string `gorm:"type:varchar(20);not null;default:'pending'"`
	LastError   string `gorm:"column:last_error;type:text;not null;default:''"`
	AppliedTime int64  `gorm:"column:applied_time;not null;default:0"`
	CreatedTime int64  `gorm:"column:created_time;not null"`
	UpdatedTime int64  `gorm:"column:updated_time;not null"`
}

func (NftRuleBinding) TableName() string { return "nft_rule_binding" }

type NftCounterState struct {
	ID            int64  `gorm:"primaryKey;autoIncrement"`
	NodeID        int64  `gorm:"column:node_id;not null;uniqueIndex:idx_nft_counter_state_key;index"`
	ForwardID     int64  `gorm:"column:forward_id;not null;uniqueIndex:idx_nft_counter_state_key;index"`
	Protocol      string `gorm:"type:varchar(10);not null;uniqueIndex:idx_nft_counter_state_key"`
	Direction     string `gorm:"type:varchar(20);not null;uniqueIndex:idx_nft_counter_state_key"`
	RuleHash      string `gorm:"column:rule_hash;type:varchar(128);not null;default:''"`
	Bytes         int64  `gorm:"not null;default:0"`
	Packets       int64  `gorm:"not null;default:0"`
	CollectedTime int64  `gorm:"column:collected_time;not null;default:0"`
	CreatedTime   int64  `gorm:"column:created_time;not null"`
	UpdatedTime   int64  `gorm:"column:updated_time;not null"`
}

func (NftCounterState) TableName() string { return "nft_counter_state" }

type SpeedLimit struct {
	DisplayOrder int64          `gorm:"not null;default:0"`
	ID           int64          `gorm:"primaryKey;autoIncrement"`
	Name         string         `gorm:"type:varchar(100);not null"`
	Speed        int            `gorm:"not null"`
	TunnelID     sql.NullInt64  `gorm:"column:tunnel_id"`
	TunnelName   sql.NullString `gorm:"column:tunnel_name;type:varchar(100)"`
	CreatedTime  int64          `gorm:"column:created_time;not null"`
	UpdatedTime  sql.NullInt64  `gorm:"column:updated_time"`
	Status       int            `gorm:"not null"`
}

func (SpeedLimit) TableName() string { return "speed_limit" }

type StatisticsFlow struct {
	ID          int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID      int64  `gorm:"column:user_id;not null" json:"userId"`
	Flow        int64  `gorm:"not null" json:"flow"`
	TotalFlow   int64  `gorm:"column:total_flow;not null" json:"totalFlow"`
	Time        string `gorm:"type:varchar(100);not null" json:"time"`
	CreatedTime int64  `gorm:"column:created_time;not null" json:"-"`
}

func (StatisticsFlow) TableName() string { return "statistics_flow" }

type Tunnel struct {
	RelayAuthMode   string         `gorm:"column:relay_auth_mode;type:varchar(20);not null;default:legacy"`
	ID              int64          `gorm:"primaryKey;autoIncrement"`
	Name            string         `gorm:"type:varchar(100);not null"`
	TrafficRatio    float64        `gorm:"column:traffic_ratio;not null;default:1.0"`
	Type            int            `gorm:"not null"`
	Protocol        string         `gorm:"type:varchar(10);not null;default:'tls'"`
	Flow            int64          `gorm:"not null"`
	CreatedTime     int64          `gorm:"column:created_time;not null"`
	UpdatedTime     int64          `gorm:"column:updated_time;not null"`
	Status          int            `gorm:"not null"`
	InIP            sql.NullString `gorm:"column:in_ip;type:text"`
	Inx             int            `gorm:"not null;default:0"`
	IPPreference    string         `gorm:"column:ip_preference;type:varchar(10);not null;default:''"`
	ProbeTargetHost string         `gorm:"column:probe_target_host;type:text;not null;default:''"`
	ProbeTargetPort int            `gorm:"column:probe_target_port;not null;default:0"`
}

func (Tunnel) TableName() string { return "tunnel" }

type UserQuota struct {
	UserID           int64  `gorm:"column:user_id;primaryKey"`
	DailyLimitGB     int64  `gorm:"column:daily_limit_gb;not null;default:0"`
	MonthlyLimitGB   int64  `gorm:"column:monthly_limit_gb;not null;default:0"`
	DailyUsedBytes   int64  `gorm:"column:daily_used_bytes;not null;default:0"`
	MonthlyUsedBytes int64  `gorm:"column:monthly_used_bytes;not null;default:0"`
	DayKey           int64  `gorm:"column:day_key;not null;default:0"`
	MonthKey         int64  `gorm:"column:month_key;not null;default:0"`
	DisabledByQuota  int    `gorm:"column:disabled_by_quota;not null;default:0"`
	DisabledAt       int64  `gorm:"column:disabled_at;not null;default:0"`
	PausedForwardIDs string `gorm:"column:paused_forward_ids;type:text;not null;default:''"`
	CreatedTime      int64  `gorm:"column:created_time;not null"`
	UpdatedTime      int64  `gorm:"column:updated_time;not null"`
}

func (UserQuota) TableName() string { return "user_quota" }

type ChainTunnel struct {
	ID        int64          `gorm:"primaryKey;autoIncrement"`
	TunnelID  int64          `gorm:"column:tunnel_id;not null"`
	ChainType string         `gorm:"column:chain_type;type:varchar(10);not null"`
	NodeID    int64          `gorm:"column:node_id;not null"`
	Port      sql.NullInt64  `gorm:"column:port"`
	Strategy  sql.NullString `gorm:"type:varchar(10)"`
	Inx       sql.NullInt64  `gorm:"column:inx"`
	Protocol  sql.NullString `gorm:"type:varchar(10)"`
	ConnectIP sql.NullString `gorm:"column:connect_ip;type:varchar(45)"`
}

func (ChainTunnel) TableName() string { return "chain_tunnel" }

type UserTunnel struct {
	ID            int64         `gorm:"primaryKey;autoIncrement"`
	UserID        int64         `gorm:"column:user_id;not null;uniqueIndex:idx_user_tunnel_unique"`
	TunnelID      int64         `gorm:"column:tunnel_id;not null;uniqueIndex:idx_user_tunnel_unique"`
	SpeedID       sql.NullInt64 `gorm:"column:speed_id"`
	Num           int           `gorm:"not null"`
	Flow          int64         `gorm:"not null"`
	FlowMiB       int64         `gorm:"column:flow_mib;not null;default:0"`
	InFlow        int64         `gorm:"column:in_flow;not null;default:0"`
	OutFlow       int64         `gorm:"column:out_flow;not null;default:0"`
	FlowResetTime int64         `gorm:"column:flow_reset_time;not null"`
	ExpTime       int64         `gorm:"column:exp_time;not null"`
	Status        int           `gorm:"not null"`
}

func (UserTunnel) TableName() string { return "user_tunnel" }

type TunnelGroup struct {
	ID          int64  `gorm:"primaryKey;autoIncrement"`
	Name        string `gorm:"type:varchar(100);not null;uniqueIndex:idx_tunnel_group_name"`
	CreatedTime int64  `gorm:"column:created_time;not null"`
	UpdatedTime int64  `gorm:"column:updated_time;not null"`
	Status      int    `gorm:"not null"`
}

func (TunnelGroup) TableName() string { return "tunnel_group" }

type UserGroup struct {
	ID          int64  `gorm:"primaryKey;autoIncrement"`
	Name        string `gorm:"type:varchar(100);not null;uniqueIndex:idx_user_group_name"`
	CreatedTime int64  `gorm:"column:created_time;not null"`
	UpdatedTime int64  `gorm:"column:updated_time;not null"`
	Status      int    `gorm:"not null"`
}

func (UserGroup) TableName() string { return "user_group" }

type TunnelGroupTunnel struct {
	ID            int64 `gorm:"primaryKey;autoIncrement"`
	TunnelGroupID int64 `gorm:"column:tunnel_group_id;not null;uniqueIndex:idx_tunnel_group_tunnel_unique"`
	TunnelID      int64 `gorm:"column:tunnel_id;not null;uniqueIndex:idx_tunnel_group_tunnel_unique"`
	CreatedTime   int64 `gorm:"column:created_time;not null"`
}

func (TunnelGroupTunnel) TableName() string { return "tunnel_group_tunnel" }

type UserGroupUser struct {
	ID          int64 `gorm:"primaryKey;autoIncrement"`
	UserGroupID int64 `gorm:"column:user_group_id;not null;uniqueIndex:idx_user_group_user_unique"`
	UserID      int64 `gorm:"column:user_id;not null;uniqueIndex:idx_user_group_user_unique"`
	CreatedTime int64 `gorm:"column:created_time;not null"`
}

func (UserGroupUser) TableName() string { return "user_group_user" }

type GroupPermission struct {
	ID            int64 `gorm:"primaryKey;autoIncrement"`
	UserGroupID   int64 `gorm:"column:user_group_id;not null;uniqueIndex:idx_group_permission_unique"`
	TunnelGroupID int64 `gorm:"column:tunnel_group_id;not null;uniqueIndex:idx_group_permission_unique"`
	CreatedTime   int64 `gorm:"column:created_time;not null"`
}

func (GroupPermission) TableName() string { return "group_permission" }

type GroupPermissionGrant struct {
	ID             int64 `gorm:"primaryKey;autoIncrement"`
	UserGroupID    int64 `gorm:"column:user_group_id;not null;uniqueIndex:idx_group_permission_grant_unique"`
	TunnelGroupID  int64 `gorm:"column:tunnel_group_id;not null;uniqueIndex:idx_group_permission_grant_unique"`
	UserTunnelID   int64 `gorm:"column:user_tunnel_id;not null;uniqueIndex:idx_group_permission_grant_unique"`
	CreatedByGroup int   `gorm:"column:created_by_group;not null;default:0"`
	CreatedTime    int64 `gorm:"column:created_time;not null"`
}

func (GroupPermissionGrant) TableName() string { return "group_permission_grant" }

// MonitorPermission grants a non-admin user access to monitoring endpoints.
// One row per user_id.
type MonitorPermission struct {
	ID          int64 `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID      int64 `gorm:"column:user_id;not null;uniqueIndex:idx_monitor_permission_user" json:"userId"`
	CreatedTime int64 `gorm:"column:created_time;not null" json:"createdTime"`
}

func (MonitorPermission) TableName() string { return "monitor_permission" }

type ViteConfig struct {
	ID    int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	Name  string `gorm:"type:varchar(200);not null;uniqueIndex" json:"name"`
	Value string `gorm:"type:text;not null" json:"value"`
	Time  int64  `gorm:"not null" json:"time"`
}

func (ViteConfig) TableName() string { return "vite_config" }

type Announcement struct {
	ID          int64         `gorm:"primaryKey;autoIncrement" json:"id"`
	Content     string        `gorm:"type:text;not null" json:"content"`
	Enabled     int           `gorm:"not null;default:1" json:"enabled"`
	CreatedTime int64         `gorm:"column:created_time;not null" json:"created_time"`
	UpdatedTime sql.NullInt64 `gorm:"column:updated_time" json:"updated_time,omitempty"`
}

func (Announcement) TableName() string { return "announcement" }

type SchemaVersion struct {
	Version int `gorm:"not null;default:0"`
}

func (SchemaVersion) TableName() string { return "schema_version" }

type PeerShare struct {
	ID             int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	Name           string `gorm:"type:text;not null" json:"name"`
	NodeID         int64  `gorm:"column:node_id;not null" json:"nodeId"`
	Token          string `gorm:"type:text;not null;uniqueIndex" json:"token"`
	MaxBandwidth   int64  `gorm:"column:max_bandwidth;default:0" json:"maxBandwidth"`
	ExpiryTime     int64  `gorm:"column:expiry_time;default:0" json:"expiryTime"`
	PortRangeStart int    `gorm:"column:port_range_start;default:0" json:"portRangeStart"`
	PortRangeEnd   int    `gorm:"column:port_range_end;default:0" json:"portRangeEnd"`
	CurrentFlow    int64  `gorm:"column:current_flow;default:0" json:"currentFlow"`
	IsActive       int    `gorm:"column:is_active;default:1" json:"isActive"`
	CreatedTime    int64  `gorm:"column:created_time;not null" json:"createdTime"`
	UpdatedTime    int64  `gorm:"column:updated_time;not null" json:"updatedTime"`
	AllowedDomains string `gorm:"column:allowed_domains;type:text;default:''" json:"allowedDomains"`
	AllowedIPs     string `gorm:"column:allowed_ips;type:text;default:''" json:"allowedIps"`
}

func (PeerShare) TableName() string { return "peer_share" }

type PeerShareRuntime struct {
	RelayAuthVersion int    `gorm:"column:relay_auth_version;not null;default:0" json:"-"`
	RelayAuth        string `gorm:"column:relay_auth;type:text;not null;default:''" json:"-"`
	ID               int64  `gorm:"primaryKey;autoIncrement"`
	ShareID          int64  `gorm:"column:share_id;not null;index:idx_peer_share_runtime_share_node_status"`
	NodeID           int64  `gorm:"column:node_id;not null;index:idx_peer_share_runtime_share_node_status"`
	ReservationID    string `gorm:"column:reservation_id;type:text;not null;uniqueIndex"`
	ResourceKey      string `gorm:"column:resource_key;type:text;not null;uniqueIndex"`
	BindingID        string `gorm:"column:binding_id;type:text;not null;default:'';index:idx_peer_share_runtime_binding_id"`
	Role             string `gorm:"type:text;not null;default:''"`
	ChainName        string `gorm:"column:chain_name;type:text;not null;default:''"`
	ServiceName      string `gorm:"column:service_name;type:text;not null;default:''"`
	Protocol         string `gorm:"type:text;not null;default:'tls'"`
	Strategy         string `gorm:"type:text;not null;default:'round'"`
	Port             int    `gorm:"not null;default:0"`
	Target           string `gorm:"type:text;not null;default:''" json:"-"`
	Applied          int    `gorm:"not null;default:0"`
	ReleasePending   int    `gorm:"column:release_pending;not null;default:0"`
	Status           int    `gorm:"not null;default:1;index:idx_peer_share_runtime_share_node_status"`
	CreatedTime      int64  `gorm:"column:created_time;not null"`
	UpdatedTime      int64  `gorm:"column:updated_time;not null"`
}

func (PeerShareRuntime) TableName() string { return "peer_share_runtime" }

type FederationTunnelBinding struct {
	ID              int64  `gorm:"primaryKey;autoIncrement"`
	TunnelID        int64  `gorm:"column:tunnel_id;not null;uniqueIndex:idx_federation_tunnel_binding_unique;index:idx_federation_tunnel_binding_tunnel"`
	NodeID          int64  `gorm:"column:node_id;not null;uniqueIndex:idx_federation_tunnel_binding_unique"`
	ChainType       int    `gorm:"column:chain_type;not null;uniqueIndex:idx_federation_tunnel_binding_unique"`
	HopInx          int    `gorm:"column:hop_inx;not null;default:0;uniqueIndex:idx_federation_tunnel_binding_unique"`
	RemoteURL       string `gorm:"column:remote_url;type:text;not null"`
	ResourceKey     string `gorm:"column:resource_key;type:text;not null;uniqueIndex"`
	RemoteBindingID string `gorm:"column:remote_binding_id;type:text;not null"`
	AllocatedPort   int    `gorm:"column:allocated_port;not null"`
	Status          int    `gorm:"not null;default:1;index:idx_federation_tunnel_binding_tunnel"`
	CreatedTime     int64  `gorm:"column:created_time;not null"`
	UpdatedTime     int64  `gorm:"column:updated_time;not null"`
}

func (FederationTunnelBinding) TableName() string { return "federation_tunnel_binding" }

// ─── Backup / Import-Export Structs ──────────────────────────────────
// These are not GORM models; they define the JSON wire format for the
// backup/restore API and MUST keep their existing json tags unchanged.

// BackupData represents the full backup structure.
type BackupData struct {
	Version      string              `json:"version"`
	ExportedAt   int64               `json:"exportedAt"`
	Users        []UserBackup        `json:"users,omitempty"`
	Nodes        []NodeBackup        `json:"nodes,omitempty"`
	Tunnels      []TunnelBackup      `json:"tunnels,omitempty"`
	Forwards     []ForwardBackup     `json:"forwards,omitempty"`
	UserTunnels  []UserTunnelBackup  `json:"userTunnels,omitempty"`
	SpeedLimits  []SpeedLimitBackup  `json:"speedLimits,omitempty"`
	TunnelGroups []TunnelGroupBackup `json:"tunnelGroups,omitempty"`
	UserGroups   []UserGroupBackup   `json:"userGroups,omitempty"`
	Permissions  []PermissionBackup  `json:"permissions,omitempty"`
	Configs      map[string]string   `json:"configs,omitempty"`
}

type UserBackup struct {
	DisplayOrder    *int64 `json:"displayOrder,omitempty"`
	ID              int64  `json:"id"`
	User            string `json:"user"`
	Pwd             string `json:"pwd"`
	RoleID          int    `json:"roleId"`
	ExpTime         int64  `json:"expTime"`
	Flow            int64  `json:"flow"`
	FlowMiB         int64  `json:"flowMiB,omitempty"`
	InFlow          int64  `json:"inFlow"`
	OutFlow         int64  `json:"outFlow"`
	FlowResetTime   int64  `json:"flowResetTime"`
	DailyQuotaGB    int64  `json:"dailyQuotaGB,omitempty"`
	MonthlyQuotaGB  int64  `json:"monthlyQuotaGB,omitempty"`
	DisabledByQuota int    `json:"disabledByQuota,omitempty"`
	QuotaDisabledAt int64  `json:"quotaDisabledAt,omitempty"`
	Num             int    `json:"num"`
	CreatedTime     int64  `json:"createdTime"`
	UpdatedTime     int64  `json:"updatedTime,omitempty"`
	Status          int    `json:"status"`
}

type NodeBackup struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Remark        string `json:"remark,omitempty"`
	ExpiryTime    int64  `json:"expiryTime,omitempty"`
	RenewalCycle  string `json:"renewalCycle,omitempty"`
	Secret        string `json:"secret"`
	ServerIP      string `json:"serverIp"`
	ServerIPv4    string `json:"serverIpV4,omitempty"`
	ServerIPv6    string `json:"serverIpV6,omitempty"`
	ExtraIPs      string `json:"extraIPs,omitempty"`
	Port          string `json:"port"`
	InterfaceName string `json:"interfaceName,omitempty"`
	Version       string `json:"version,omitempty"`
	HTTP          int    `json:"http"`
	TLS           int    `json:"tls"`
	Socks         int    `json:"socks"`
	CreatedTime   int64  `json:"createdTime"`
	UpdatedTime   int64  `json:"updatedTime,omitempty"`
	Status        int    `json:"status"`
	TCPListenAddr string `json:"tcpListenAddr"`
	UDPListenAddr string `json:"udpListenAddr"`
	Inx           int    `json:"inx"`
	IsRemote      int    `json:"isRemote"`
	RemoteURL     string `json:"remoteUrl,omitempty"`
	RemoteToken   string `json:"remoteToken,omitempty"`
	RemoteConfig  string `json:"remoteConfig,omitempty"`
}

type TunnelBackup struct {
	RelayAuthMode   string              `json:"relayAuthMode,omitempty"`
	ID              int64               `json:"id"`
	Name            string              `json:"name"`
	TrafficRatio    float64             `json:"trafficRatio"`
	Type            int                 `json:"type"`
	Protocol        string              `json:"protocol"`
	Flow            int64               `json:"flow"`
	CreatedTime     int64               `json:"createdTime"`
	UpdatedTime     int64               `json:"updatedTime"`
	Status          int                 `json:"status"`
	InIP            string              `json:"inIp,omitempty"`
	Inx             int                 `json:"inx"`
	IPPreference    string              `json:"ipPreference,omitempty"`
	ProbeTargetHost string              `json:"probeTargetHost,omitempty"`
	ProbeTargetPort int                 `json:"probeTargetPort,omitempty"`
	ChainTunnels    []ChainTunnelBackup `json:"chainTunnels,omitempty"`
}

type ChainTunnelBackup struct {
	ID        int64  `json:"id"`
	TunnelID  int64  `json:"tunnelId"`
	ChainType string `json:"chainType"`
	NodeID    int64  `json:"nodeId"`
	Port      int    `json:"port,omitempty"`
	Strategy  string `json:"strategy,omitempty"`
	Inx       int    `json:"inx,omitempty"`
	Protocol  string `json:"protocol,omitempty"`
}

type ForwardBackup struct {
	ID                   int64                `json:"id"`
	UserID               int64                `json:"userId"`
	UserName             string               `json:"userName"`
	Name                 string               `json:"name"`
	TunnelID             int64                `json:"tunnelId"`
	RemoteAddr           string               `json:"remoteAddr"`
	Strategy             string               `json:"strategy"`
	InFlow               int64                `json:"inFlow"`
	OutFlow              int64                `json:"outFlow"`
	CreatedTime          int64                `json:"createdTime"`
	UpdatedTime          int64                `json:"updatedTime"`
	Status               int                  `json:"status"`
	Inx                  int                  `json:"inx"`
	SpeedID              *int64               `json:"speedId,omitempty"`
	IPMaxConn            int                  `json:"ipMaxConn,omitempty"`
	IPSpeedID            *int64               `json:"ipSpeedId,omitempty"`
	ForwardPorts         *[]ForwardPortBackup `json:"forwardPorts,omitempty"`
	ProxyProtocol        int                  `json:"proxyProtocol"`
	ProxyProtocolReceive int                  `json:"proxyProtocolReceive,omitempty"`
	ProxyProtocolSend    int                  `json:"proxyProtocolSend,omitempty"`
}

type ForwardPortBackup struct {
	NodeID int64 `json:"nodeId"`
	Port   int   `json:"port"`
}

type UserTunnelBackup struct {
	ID            int64 `json:"id"`
	UserID        int64 `json:"userId"`
	TunnelID      int64 `json:"tunnelId"`
	SpeedID       int64 `json:"speedId,omitempty"`
	Num           int   `json:"num"`
	Flow          int64 `json:"flow"`
	FlowMiB       int64 `json:"flowMiB,omitempty"`
	InFlow        int64 `json:"inFlow"`
	OutFlow       int64 `json:"outFlow"`
	FlowResetTime int64 `json:"flowResetTime"`
	ExpTime       int64 `json:"expTime"`
	Status        int   `json:"status"`
}

type SpeedLimitBackup struct {
	DisplayOrder *int64 `json:"displayOrder,omitempty"`
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Speed        int64  `json:"speed"`
	TunnelID     *int64 `json:"tunnelId,omitempty"`
	TunnelName   string `json:"tunnelName,omitempty"`
	CreatedTime  int64  `json:"createdTime"`
	UpdatedTime  int64  `json:"updatedTime,omitempty"`
	Status       int    `json:"status"`
}

type TunnelGroupBackup struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	CreatedTime int64   `json:"createdTime"`
	UpdatedTime int64   `json:"updatedTime"`
	Status      int     `json:"status"`
	Tunnels     []int64 `json:"tunnels,omitempty"`
}

type UserGroupBackup struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	CreatedTime int64   `json:"createdTime"`
	UpdatedTime int64   `json:"updatedTime"`
	Status      int     `json:"status"`
	Users       []int64 `json:"users,omitempty"`
}

type PermissionBackup struct {
	ID             int64                   `json:"id"`
	UserGroupID    int64                   `json:"userGroupId"`
	TunnelGroupID  int64                   `json:"tunnelGroupId"`
	CreatedTime    int64                   `json:"createdTime"`
	CreatedByGroup int                     `json:"createdByGroup"`
	Grants         []PermissionGrantBackup `json:"grants,omitempty"`
}

type PermissionGrantBackup struct {
	ID             int64 `json:"id"`
	UserGroupID    int64 `json:"userGroupId"`
	TunnelGroupID  int64 `json:"tunnelGroupId"`
	UserTunnelID   int64 `json:"userTunnelId"`
	CreatedTime    int64 `json:"createdTime"`
	CreatedByGroup int   `json:"createdByGroup"`
}

// ImportResult contains the result of an import operation.
type ImportResult struct {
	UsersImported        int         `json:"usersImported"`
	NodesImported        int         `json:"nodesImported"`
	TunnelsImported      int         `json:"tunnelsImported"`
	ForwardsImported     int         `json:"forwardsImported"`
	UserTunnelsImported  int         `json:"userTunnelsImported"`
	SpeedLimitsImported  int         `json:"speedLimitsImported"`
	TunnelGroupsImported int         `json:"tunnelGroupsImported"`
	UserGroupsImported   int         `json:"userGroupsImported"`
	PermissionsImported  int         `json:"permissionsImported"`
	ConfigsImported      int         `json:"configsImported"`
	AutoBackup           *BackupData `json:"autoBackup,omitempty"`
}

// ─── View Structs (used by Repository, not GORM models) ─────────────
// These are used for JOIN query results that don't map 1:1 to a table.

// ForwardRecord is a minimal forward view used by control plane and flow policy.
type ForwardRecord struct {
	ID                   int64
	UserID               int64
	UserName             string
	Name                 string
	TunnelID             int64
	PageGroupID          int64
	Protocol             string
	RemoteAddr           string
	Strategy             string
	InFlow               int64
	OutFlow              int64
	TrafficLimitBytes    int64
	LimitPaused          int
	Status               int
	SpeedID              sql.NullInt64
	MaxConn              int
	IPMaxConn            int
	IPSpeedID            sql.NullInt64
	ProxyProtocol        int
	ProxyProtocolReceive int
	ProxyProtocolSend    int
}

// TunnelRecord is a minimal tunnel view used by control plane.
type TunnelRecord struct {
	RelayAuthMode   string
	ID              int64
	Type            int
	Status          int
	Flow            int64
	TrafficRatio    float64
	Protocol        string
	InIP            string
	IPPreference    string
	ProbeTargetHost string
	ProbeTargetPort int
}

type UserQuotaView struct {
	UserID           int64
	DailyLimitGB     int64
	MonthlyLimitGB   int64
	DailyUsedBytes   int64
	MonthlyUsedBytes int64
	DayKey           int64
	MonthKey         int64
	DisabledByQuota  int
	DisabledAt       int64
	PausedForwardIDs string
}

// ForwardPortRecord is a forward port mapping used by control plane.
type ForwardPortRecord struct {
	NodeID int64
	Port   int
	InIP   string
}

// NodeRecord is a node view used by control plane.
type NodeRecord struct {
	ID            int64
	Name          string
	ServerIP      string
	ServerIPv4    string
	ServerIPv6    string
	ExtraIPs      string
	Status        int
	PortRange     string
	TCPListenAddr string
	UDPListenAddr string
	InterfaceName string
	IsRemote      int
	ForwardMode   string
	RemoteURL     string
	RemoteToken   string
	RemoteConfig  string
}

type ChainNodeRecord struct {
	ChainType int
	Inx       int64
	NodeID    int64
	Port      int
	NodeName  string
	Protocol  string
	Strategy  string
	ConnectIP string
}

type UserTunnelLimiterInfo struct {
	UserTunnelID int64
	LimiterID    *int64
	Speed        *int
}

// UserFlowSnapshot holds a user's current flow counters (used by stats job).
type UserFlowSnapshot struct {
	UserID  int64
	InFlow  int64
	OutFlow int64
}

// ExpiredUserTunnel holds minimal info for an expired user_tunnel row.
type ExpiredUserTunnel struct {
	ID       int64
	UserID   int64
	TunnelID int64
}

// UserTunnelDetail is a joined view of user_tunnel + tunnel + speed_limit.
type UserTunnelDetail struct {
	ID            int64
	UserID        int64
	TunnelID      int64
	TunnelName    string
	Status        int
	TunnelFlow    int
	Flow          int64
	FlowMiB       int64 `gorm:"column:flow_mib"`
	InFlow        int64
	OutFlow       int64
	Num           int
	FlowResetTime int64
	ExpTime       int64
	SpeedID       sql.NullInt64
	SpeedLimit    sql.NullString
	Speed         sql.NullInt64
}

// UserForwardDetail is a joined view of forward + tunnel.
type UserForwardDetail struct {
	ID         int64
	Name       string
	TunnelID   int64
	TunnelName string
	InIP       string
	InPort     sql.NullInt64
	RemoteAddr string
	InFlow     int64
	OutFlow    int64
	Status     int
	CreatedAt  int64
}

type NodeMetric struct {
	ID          int64   `gorm:"primaryKey;autoIncrement" json:"id"`
	NodeID      int64   `gorm:"column:node_id;not null;index:idx_node_metric_node_time,priority:1" json:"nodeId"`
	Timestamp   int64   `gorm:"not null;index:idx_node_metric_node_time,priority:2;index:idx_node_metric_time" json:"timestamp"`
	CPUUsage    float64 `gorm:"column:cpu_usage" json:"cpuUsage"`
	MemUsage    float64 `gorm:"column:mem_usage" json:"memoryUsage"`
	DiskUsage   float64 `gorm:"column:disk_usage" json:"diskUsage"`
	NetInBytes  int64   `gorm:"column:net_in_bytes" json:"netInBytes"`
	NetOutBytes int64   `gorm:"column:net_out_bytes" json:"netOutBytes"`
	NetInSpeed  int64   `gorm:"column:net_in_speed" json:"netInSpeed"`
	NetOutSpeed int64   `gorm:"column:net_out_speed" json:"netOutSpeed"`
	Load1       float64 `gorm:"column:load1" json:"load1"`
	Load5       float64 `gorm:"column:load5" json:"load5"`
	Load15      float64 `gorm:"column:load15" json:"load15"`
	TCPConns    int64   `gorm:"column:tcp_conns" json:"tcpConns"`
	UDPConns    int64   `gorm:"column:udp_conns" json:"udpConns"`
	Uptime      int64   `gorm:"column:uptime" json:"uptime"`
}

func (NodeMetric) TableName() string { return "node_metric" }

type TunnelMetric struct {
	ID           int64   `gorm:"primaryKey;autoIncrement" json:"id"`
	TunnelID     int64   `gorm:"column:tunnel_id;not null;uniqueIndex:idx_tunnel_metric_tunnel_time,priority:1" json:"tunnelId"`
	NodeID       int64   `gorm:"column:node_id;not null;uniqueIndex:idx_tunnel_metric_tunnel_time,priority:2" json:"nodeId"`
	Timestamp    int64   `gorm:"not null;uniqueIndex:idx_tunnel_metric_tunnel_time,priority:3;index:idx_tunnel_metric_time" json:"timestamp"`
	BytesIn      int64   `gorm:"column:bytes_in" json:"bytesIn"`
	BytesOut     int64   `gorm:"column:bytes_out" json:"bytesOut"`
	Connections  int64   `gorm:"column:connections" json:"connections"`
	Errors       int64   `gorm:"column:errors" json:"errors"`
	AvgLatencyMs float64 `gorm:"column:avg_latency_ms" json:"avgLatencyMs"`
}

func (TunnelMetric) TableName() string { return "tunnel_metric" }

type ServiceMonitor struct {
	ID          int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	Name        string `gorm:"type:varchar(100);not null" json:"name"`
	Type        string `gorm:"type:varchar(20);not null" json:"type"`
	Target      string `gorm:"type:text;not null" json:"target"`
	IntervalSec int    `gorm:"column:interval_sec;not null;default:60" json:"intervalSec"`
	TimeoutSec  int    `gorm:"column:timeout_sec;not null;default:5" json:"timeoutSec"`
	NodeID      int64  `gorm:"column:node_id;index" json:"nodeId"`
	Enabled     int    `gorm:"not null;default:1" json:"enabled"`
	CreatedTime int64  `gorm:"column:created_time;not null" json:"createdTime"`
	UpdatedTime int64  `gorm:"column:updated_time;not null" json:"updatedTime"`
}

func (ServiceMonitor) TableName() string { return "service_monitor" }

type ServiceMonitorResult struct {
	ID           int64   `gorm:"primaryKey;autoIncrement" json:"id"`
	MonitorID    int64   `gorm:"column:monitor_id;not null;index:idx_monitor_result_monitor_time,priority:1" json:"monitorId"`
	NodeID       int64   `gorm:"column:node_id;not null;index" json:"nodeId"`
	Timestamp    int64   `gorm:"not null;index:idx_monitor_result_monitor_time,priority:2" json:"timestamp"`
	Success      int     `gorm:"not null" json:"success"`
	LatencyMs    float64 `gorm:"column:latency_ms" json:"latencyMs"`
	StatusCode   int     `gorm:"column:status_code" json:"statusCode"`
	ErrorMessage string  `gorm:"column:error_message;type:text" json:"errorMessage"`
}

func (ServiceMonitorResult) TableName() string { return "service_monitor_result" }

// BusinessHealth is the latest durable automatic health snapshot for one
// enabled Forward or IX Route. DetailsJSON contains segmented diagnosis
// evidence, not desired runtime configuration.
type BusinessHealth struct {
	ID              int64   `gorm:"primaryKey;autoIncrement" json:"id"`
	BusinessType    string  `gorm:"column:business_type;type:varchar(20);not null;uniqueIndex:idx_business_health_key" json:"businessType"`
	BusinessID      int64   `gorm:"column:business_id;not null;uniqueIndex:idx_business_health_key" json:"businessId"`
	Status          string  `gorm:"type:varchar(20);not null;default:'waiting'" json:"status"`
	DetailsJSON     string  `gorm:"column:details_json;type:text;not null;default:'[]'" json:"-"`
	LatencyMS       float64 `gorm:"column:latency_ms;not null;default:0" json:"latencyMs"`
	FailureStage    string  `gorm:"column:failure_stage;type:varchar(30);not null;default:''" json:"failureStage"`
	FailureReason   string  `gorm:"column:failure_reason;type:text;not null;default:''" json:"failureReason"`
	FailureStreak   int     `gorm:"column:failure_streak;not null;default:0" json:"failureStreak"`
	SuccessStreak   int     `gorm:"column:success_streak;not null;default:0" json:"successStreak"`
	Generation      int64   `gorm:"not null;default:0" json:"generation"`
	CheckedTime     int64   `gorm:"column:checked_time;not null;default:0" json:"checkedTime"`
	LastSuccessTime int64   `gorm:"column:last_success_time;not null;default:0" json:"lastSuccessTime"`
	RecoveredTime   int64   `gorm:"column:recovered_time;not null;default:0" json:"recoveredTime"`
	CreatedTime     int64   `gorm:"column:created_time;not null" json:"createdTime"`
	UpdatedTime     int64   `gorm:"column:updated_time;not null" json:"updatedTime"`
}

func (BusinessHealth) TableName() string { return "business_health" }

// BusinessFaultIncident persists deduplicated 7-day business fault events.
// One active incident represents one continuous fault until confirmed recovery
// or clean lifecycle closure (pause/limit_paused/delete/path_changed).
type BusinessFaultIncident struct {
	ID            int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	BusinessType  string `gorm:"column:business_type;size:32;not null;index:idx_bfi_biz_status" json:"businessType"`
	SubType       string `gorm:"column:sub_type;size:32;not null" json:"subType"`
	BusinessID    int64  `gorm:"column:business_id;not null;index:idx_bfi_biz_status" json:"businessId"`
	BusinessName  string `gorm:"column:business_name;size:255;not null" json:"businessName"`
	EntryNodeID   int64  `gorm:"column:entry_node_id;not null;default:0" json:"entryNodeId"`
	EntryNodeName string `gorm:"column:entry_node_name;size:255;not null;default:''" json:"entryNodeName"`
	IXNodeID      int64  `gorm:"column:ix_node_id;not null;default:0" json:"ixNodeId"`
	IXNodeName    string `gorm:"column:ix_node_name;size:255;not null;default:''" json:"ixNodeName"`
	TargetSummary string `gorm:"column:target_summary;size:512;not null;default:''" json:"targetSummary"`
	Status        string `gorm:"column:status;size:32;not null;index:idx_bfi_biz_status;index:idx_bfi_status_ended" json:"status"`
	CloseReason   string `gorm:"column:close_reason;size:64;not null;default:''" json:"closeReason"`
	FailureStage  string `gorm:"column:failure_stage;size:64;not null;default:''" json:"failureStage"`
	FailureLabel  string `gorm:"column:failure_label;size:255;not null;default:''" json:"failureLabel"`
	FailureReason string `gorm:"column:failure_reason;type:text;not null;default:''" json:"failureReason"`
	StartedTime   int64  `gorm:"column:started_time;not null;index:idx_bfi_started" json:"startedTime"`
	LastSeenTime  int64  `gorm:"column:last_seen_time;not null" json:"lastSeenTime"`
	EndedTime     int64  `gorm:"column:ended_time;not null;default:0;index:idx_bfi_status_ended" json:"endedTime"`
	DurationMS    int64  `gorm:"column:duration_ms;not null;default:0" json:"durationMs"`
	FailureCount  int    `gorm:"column:failure_count;not null;default:1" json:"failureCount"`
	CreatedTime   int64  `gorm:"column:created_time;not null" json:"createdTime"`
	UpdatedTime   int64  `gorm:"column:updated_time;not null" json:"updatedTime"`
}

func (BusinessFaultIncident) TableName() string { return "business_fault_incident" }

// NodeEventLog persists Panel-side per-node lifecycle & troubleshooting events (7-day retention, deduplicated).
type NodeEventLog struct {
	ID              int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	NodeID          int64  `gorm:"column:node_id;not null;index:idx_nel_node_time" json:"nodeId"`
	EventType       string `gorm:"column:event_type;size:64;not null;index:idx_nel_node_time" json:"eventType"`
	Level           string `gorm:"column:level;size:16;not null;default:'info'" json:"level"`
	Title           string `gorm:"column:title;size:128;not null" json:"title"`
	Message         string `gorm:"column:message;type:text;not null" json:"message"`
	TechnicalDetail string `gorm:"column:technical_detail;type:text;not null;default:''" json:"technicalDetail"`
	Recovered       int    `gorm:"column:recovered;not null;default:0" json:"recovered"`
	Occurrences     int    `gorm:"column:occurrences;not null;default:1" json:"occurrences"`
	FirstTime       int64  `gorm:"column:first_time;not null" json:"firstTime"`
	LastTime        int64  `gorm:"column:last_time;not null;index:idx_nel_node_time;index:idx_nel_last_time" json:"lastTime"`
	CreatedTime     int64  `gorm:"column:created_time;not null" json:"createdTime"`
	UpdatedTime     int64  `gorm:"column:updated_time;not null" json:"updatedTime"`
}

func (NodeEventLog) TableName() string { return "node_event_log" }

// TunnelQuality stores periodic probe results for a tunnel.
// Unlike the old upsert model, rows accumulate for history/charting.
// Old rows are pruned periodically (default: keep 24h).
type TunnelQuality struct {
	ID                 int64   `gorm:"primaryKey;autoIncrement" json:"id"`
	TunnelID           int64   `gorm:"column:tunnel_id;not null;index:idx_tunnel_quality_tunnel_time,priority:1" json:"tunnelId"`
	EntryToExitLatency float64 `gorm:"column:entry_to_exit_latency" json:"entryToExitLatency"`
	ExitToBingLatency  float64 `gorm:"column:exit_to_bing_latency" json:"exitToBingLatency"`
	EntryToExitLoss    float64 `gorm:"column:entry_to_exit_loss" json:"entryToExitLoss"`
	ExitToBingLoss     float64 `gorm:"column:exit_to_bing_loss" json:"exitToBingLoss"`
	Success            int     `gorm:"not null;default:1" json:"success"`
	ErrorMessage       string  `gorm:"column:error_message;type:text" json:"errorMessage,omitempty"`
	Timestamp          int64   `gorm:"not null;index:idx_tunnel_quality_tunnel_time,priority:2;index:idx_tunnel_quality_time" json:"timestamp"`
	ChainDetails       string  `gorm:"column:chain_details;type:text" json:"chainDetails,omitempty"`
}

func (TunnelQuality) TableName() string { return "tunnel_quality" }

// PeerShareResource is the durable desired state for a namespaced peer command.
// Rows are retained as tombstones until deletion has been acknowledged.
type PeerShareResource struct {
	ID                  int64  `gorm:"primaryKey;autoIncrement"`
	ShareID             int64  `gorm:"column:share_id;not null;uniqueIndex:idx_peer_share_resource_key"`
	NodeID              int64  `gorm:"column:node_id;not null;index"`
	Kind                string `gorm:"type:text;not null;uniqueIndex:idx_peer_share_resource_key"`
	OriginalName        string `gorm:"column:original_name;type:text;not null;uniqueIndex:idx_peer_share_resource_key"`
	RuntimeName         string `gorm:"column:runtime_name;type:text;not null;index"`
	LegacyNames         string `gorm:"column:legacy_names;type:text;not null;default:''"`
	LegacyServiceBase   string `gorm:"column:legacy_service_base;type:text;not null;default:''"`
	ReleaseLegacyFamily bool   `gorm:"column:release_legacy_family;not null;default:false"`
	Config              string `gorm:"type:text;not null;default:''"`
	DesiredState        string `gorm:"column:desired_state;type:text;not null;default:'active'"`
	Applied             int    `gorm:"not null;default:0"`
	UpdatedTime         int64  `gorm:"column:updated_time;not null"`
}

func (PeerShareResource) TableName() string { return "peer_share_resource" }

// IXPortPool declares how listener ports may be allocated on one concrete
// Node identity. A full pool represents a directly reachable node; NAT pools
// require explicit IXPortResource rows before allocation.
type IXPortPool struct {
	ID          int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	NodeID      int64  `gorm:"column:node_id;not null;uniqueIndex:idx_ix_port_pool_node_name" json:"nodeId"`
	Name        string `gorm:"type:varchar(100);not null;uniqueIndex:idx_ix_port_pool_node_name" json:"name"`
	Kind        string `gorm:"type:varchar(20);not null" json:"kind"`
	RangeStart  int    `gorm:"column:range_start;not null;default:1" json:"rangeStart"`
	RangeEnd    int    `gorm:"column:range_end;not null;default:65535" json:"rangeEnd"`
	NextPort    int    `gorm:"column:next_port;not null;default:1" json:"nextPort"`
	Status      int    `gorm:"not null;default:1" json:"status"`
	CreatedTime int64  `gorm:"column:created_time;not null" json:"createdTime"`
	UpdatedTime int64  `gorm:"column:updated_time;not null" json:"updatedTime"`
}

func (IXPortPool) TableName() string { return "ix_port_pool" }

// IXPortResource separates a provider-facing NAT endpoint from the actual
// listener endpoint. Direct-node resources use identical public/internal ports.
type IXPortResource struct {
	ID                 int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	PoolID             int64  `gorm:"column:pool_id;not null;index" json:"poolId"`
	NodeID             int64  `gorm:"column:node_id;not null;uniqueIndex:idx_ix_port_resource_internal" json:"nodeId"`
	PublicIP           string `gorm:"column:public_ip;type:varchar(255);not null;default:''" json:"publicIp"`
	PublicPort         int    `gorm:"column:public_port;not null;default:0" json:"publicPort"`
	InternalIP         string `gorm:"column:internal_ip;type:varchar(255);not null;default:''" json:"internalIp"`
	InternalPort       int    `gorm:"column:internal_port;not null;uniqueIndex:idx_ix_port_resource_internal" json:"internalPort"`
	TCPMapped          bool   `gorm:"column:tcp_mapped;not null;default:false" json:"tcpMapped"`
	UDPMapped          bool   `gorm:"column:udp_mapped;not null;default:false" json:"udpMapped"`
	VerificationStatus string `gorm:"column:verification_status;type:varchar(20);not null;default:'unverified'" json:"verificationStatus"`
	Excluded           bool   `gorm:"not null;default:false" json:"excluded"`
	ReservedReason     string `gorm:"column:reserved_reason;type:text;not null;default:''" json:"reservedReason"`
	CreatedTime        int64  `gorm:"column:created_time;not null" json:"createdTime"`
	UpdatedTime        int64  `gorm:"column:updated_time;not null" json:"updatedTime"`
}

func (IXPortResource) TableName() string { return "ix_port_resource" }

// IXPortLease is append-only across ownership generations. LeaseKey is the
// active uniqueness token; release replaces it with a tombstone key so the
// same Node/port/protocol can be allocated again without losing history.
type IXPortLease struct {
	ID               int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	PoolID           int64  `gorm:"column:pool_id;not null;index" json:"poolId"`
	ResourceID       int64  `gorm:"column:resource_id;not null;index" json:"resourceId"`
	NodeID           int64  `gorm:"column:node_id;not null;index" json:"nodeId"`
	InternalPort     int    `gorm:"column:internal_port;not null" json:"internalPort"`
	Protocol         string `gorm:"type:varchar(10);not null" json:"protocol"`
	LeaseKey         string `gorm:"column:lease_key;type:varchar(255);not null;uniqueIndex" json:"-"`
	OwnerType        string `gorm:"column:owner_type;type:varchar(40);not null" json:"ownerType"`
	OwnerID          int64  `gorm:"column:owner_id;not null;index" json:"ownerId"`
	Manual           bool   `gorm:"not null;default:false" json:"manual"`
	State            string `gorm:"type:varchar(20);not null;index;default:'active'" json:"state"`
	ReleaseRequested int64  `gorm:"column:release_requested;not null;default:0" json:"releaseRequested"`
	ReleasedTime     int64  `gorm:"column:released_time;not null;default:0" json:"releasedTime"`
	CreatedTime      int64  `gorm:"column:created_time;not null" json:"createdTime"`
	UpdatedTime      int64  `gorm:"column:updated_time;not null" json:"updatedTime"`
}

func (IXPortLease) TableName() string { return "ix_port_lease" }

type IXPortObservation struct {
	ID           int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	NodeID       int64  `gorm:"column:node_id;not null;uniqueIndex:idx_ix_port_observation" json:"nodeId"`
	InternalPort int    `gorm:"column:internal_port;not null;uniqueIndex:idx_ix_port_observation" json:"internalPort"`
	Protocol     string `gorm:"type:varchar(10);not null;uniqueIndex:idx_ix_port_observation" json:"protocol"`
	RuntimeName  string `gorm:"column:runtime_name;type:varchar(255);not null;default:''" json:"runtimeName"`
	State        string `gorm:"type:varchar(20);not null" json:"state"`
	Error        string `gorm:"type:text;not null;default:''" json:"error"`
	ObservedTime int64  `gorm:"column:observed_time;not null" json:"observedTime"`
}

func (IXPortObservation) TableName() string { return "ix_port_observation" }

// IXPathProfile is a static GZ-to-IX composition. It intentionally has no
// Tunnel foreign key and never starts runtime services by itself.
type IXPathProfile struct {
	ID          int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	Name        string `gorm:"type:varchar(100);not null;uniqueIndex" json:"name"`
	EntryNodeID int64  `gorm:"column:entry_node_id;not null;index" json:"entryNodeId"`
	IXNodeID    int64  `gorm:"column:ix_node_id;not null;index" json:"ixNodeId"`
	EntryPoolID  int64  `gorm:"column:entry_pool_id;not null;index" json:"entryPoolId"`
	IXPoolID     int64  `gorm:"column:ix_pool_id;not null;index" json:"ixPoolId"`
	ProtocolMode string `gorm:"column:protocol_mode;type:varchar(20);not null;default:''" json:"protocolMode"`
	Status       int    `gorm:"not null;default:1" json:"status"`
	CreatedTime int64  `gorm:"column:created_time;not null" json:"createdTime"`
	UpdatedTime int64  `gorm:"column:updated_time;not null" json:"updatedTime"`
}

func (IXPathProfile) TableName() string { return "ix_path_profile" }

type IXRoute struct {
	ID             int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	PathProfileID  int64  `gorm:"column:path_profile_id;not null;index" json:"pathProfileId"`
	Name           string `gorm:"type:varchar(100);not null" json:"name"`
	EntryPort      int    `gorm:"column:entry_port;not null;default:0" json:"entryPort"`
	IXPublicPort   int    `gorm:"column:ix_public_port;not null;default:0" json:"ixPublicPort"`
	IXInternalPort int    `gorm:"column:ix_internal_port;not null;default:0" json:"ixInternalPort"`
	LandingHost    string `gorm:"column:landing_host;type:varchar(255);not null" json:"landingHost"`
	LandingPort    int    `gorm:"column:landing_port;not null" json:"landingPort"`
	ProtocolMode   string `gorm:"column:protocol_mode;type:varchar(20);not null;default:'tcp_udp'" json:"protocolMode"`
	DesiredState   string `gorm:"column:desired_state;type:varchar(20);not null;default:'active'" json:"desiredState"`
	ObservedState  string `gorm:"column:observed_state;type:varchar(30);not null;default:'pending'" json:"observedState"`
	LastError      string `gorm:"column:last_error;type:text;not null;default:''" json:"lastError"`
	InFlow         int64  `gorm:"column:in_flow;not null;default:0" json:"inFlow"`
	OutFlow        int64  `gorm:"column:out_flow;not null;default:0" json:"outFlow"`
	TrafficResetAt    int64  `gorm:"column:traffic_reset_at;not null;default:0" json:"trafficResetAt"`
	TrafficLimitBytes int64  `gorm:"column:traffic_limit_bytes;not null;default:0" json:"trafficLimitBytes"`
	LimitPaused       int    `gorm:"column:limit_paused;not null;default:0" json:"limitPaused"`
	CreatedTime    int64  `gorm:"column:created_time;not null" json:"createdTime"`
	UpdatedTime    int64  `gorm:"column:updated_time;not null" json:"updatedTime"`
}

func (IXRoute) TableName() string { return "ix_route" }

type IXRouteRuntime struct {
	ID            int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	RouteID       int64  `gorm:"column:route_id;not null;uniqueIndex:idx_ix_route_runtime_lane;index" json:"routeId"`
	NodeID        int64  `gorm:"column:node_id;not null;uniqueIndex:idx_ix_route_runtime_lane;index" json:"nodeId"`
	Role          string `gorm:"type:varchar(20);not null;uniqueIndex:idx_ix_route_runtime_lane" json:"role"`
	Protocol      string `gorm:"type:varchar(10);not null;uniqueIndex:idx_ix_route_runtime_lane" json:"protocol"`
	ServiceName   string `gorm:"column:service_name;type:varchar(255);not null;uniqueIndex" json:"serviceName"`
	Config        string `gorm:"type:text;not null" json:"-"`
	DesiredState  string `gorm:"column:desired_state;type:varchar(20);not null;default:'active'" json:"desiredState"`
	ObservedState string `gorm:"column:observed_state;type:varchar(30);not null;default:'pending'" json:"observedState"`
	Applied       bool   `gorm:"not null;default:false" json:"applied"`
	LastError     string `gorm:"column:last_error;type:text;not null;default:''" json:"lastError"`
	Generation    int64  `gorm:"not null;default:1" json:"generation"`
	CreatedTime   int64  `gorm:"column:created_time;not null" json:"createdTime"`
	UpdatedTime   int64  `gorm:"column:updated_time;not null" json:"updatedTime"`
}

func (IXRouteRuntime) TableName() string { return "ix_route_runtime" }

// IXRouteDiagnosis stores the immutable evidence returned by one user-triggered
// segmented diagnosis. ResultJSON preserves per-leg method and proof level.
type IXRouteDiagnosis struct {
	ID            int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	RouteID       int64  `gorm:"column:route_id;not null;index" json:"routeId"`
	ProtocolMode  string `gorm:"column:protocol_mode;type:varchar(20);not null" json:"protocolMode"`
	PayloadEcho   bool   `gorm:"column:payload_echo;not null;default:false" json:"payloadEcho"`
	OverallStatus string `gorm:"column:overall_status;type:varchar(20);not null" json:"overallStatus"`
	ResultJSON    string `gorm:"column:result_json;type:text;not null" json:"-"`
	StartedTime   int64  `gorm:"column:started_time;not null" json:"startedTime"`
	CompletedTime int64  `gorm:"column:completed_time;not null" json:"completedTime"`
}

func (IXRouteDiagnosis) TableName() string { return "ix_route_diagnosis" }

// IXRouteMigration is a durable edit journal. New leases remain owned by this
// record until both Agents acknowledge the replacement Runtime set.
type IXRouteMigration struct {
	ID                  int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	RouteID             int64  `gorm:"column:route_id;not null;index" json:"routeId"`
	ActiveKey           string `gorm:"column:active_key;type:varchar(100);not null;uniqueIndex" json:"-"`
	State               string `gorm:"type:varchar(30);not null" json:"state"`
	OldRouteJSON        string `gorm:"column:old_route_json;type:text;not null;default:''" json:"-"`
	NewRouteJSON        string `gorm:"column:new_route_json;type:text;not null;default:''" json:"-"`
	OldRuntimesJSON     string `gorm:"column:old_runtimes_json;type:text;not null;default:''" json:"-"`
	NewRuntimesJSON     string `gorm:"column:new_runtimes_json;type:text;not null;default:''" json:"-"`
	ReleaseLeaseIDsJSON string `gorm:"column:release_lease_ids_json;type:text;not null;default:'[]'" json:"-"`
	LastError           string `gorm:"column:last_error;type:text;not null;default:''" json:"lastError"`
	CreatedTime         int64  `gorm:"column:created_time;not null" json:"createdTime"`
	UpdatedTime         int64  `gorm:"column:updated_time;not null" json:"updatedTime"`
}

func (IXRouteMigration) TableName() string { return "ix_route_migration" }

type FlowUploadReceipt struct {
	ID          int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	NodeID      int64  `gorm:"column:node_id;not null;uniqueIndex:idx_flow_upload_receipt" json:"nodeId"`
	ReportID    string `gorm:"column:report_id;type:varchar(64);not null;uniqueIndex:idx_flow_upload_receipt" json:"reportId"`
	CreatedTime int64  `gorm:"column:created_time;not null;index" json:"createdTime"`
}

func (FlowUploadReceipt) TableName() string { return "flow_upload_receipt" }
