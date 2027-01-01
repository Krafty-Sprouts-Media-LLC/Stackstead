package dokploy

// What the importer reads from Dokploy, with the JSON names Dokploy's own
// schema uses (packages/server/src/db/schema/*.ts in the Dokploy release the
// importer targets). Only the fields the mapping needs are kept.

import "encoding/json"

// Project is a Dokploy project with its environments.
type Project struct {
	ProjectID    string        `json:"projectId"`
	Name         string        `json:"name"`
	Env          string        `json:"env"`
	Environments []Environment `json:"environments"`
}

// Environment is one of a project's environments, with its services listed.
type Environment struct {
	EnvironmentID string       `json:"environmentId"`
	Name          string       `json:"name"`
	Env           string       `json:"env"`
	IsDefault     bool         `json:"isDefault"`
	Applications  []ServiceRef `json:"applications"`
	Compose       []ServiceRef `json:"compose"`
	Postgres      []ServiceRef `json:"postgres"`
	Mysql         []ServiceRef `json:"mysql"`
	Mariadb       []ServiceRef `json:"mariadb"`
	Mongo         []ServiceRef `json:"mongo"`
	Redis         []ServiceRef `json:"redis"`
	Libsql        []ServiceRef `json:"libsql"`
}

// ServiceRef is a service as project.all lists it: Dokploy names its id
// after its kind (applicationId, composeId, postgresId...), read into ID.
type ServiceRef struct {
	ID       string  `json:"-"`
	Name     string  `json:"name"`
	AppName  string  `json:"appName"`
	ServerID *string `json:"serverId"`
}

// idKeys are the id fields Dokploy uses, one per kind of service.
var idKeys = []string{"applicationId", "composeId", "postgresId", "mysqlId", "mariadbId", "mongoId", "redisId", "libsqlId"}

// firstID returns the first kind-named id field present in raw.
func firstID(raw []byte) string {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	for _, k := range idKeys {
		var id string
		if v, ok := m[k]; ok && json.Unmarshal(v, &id) == nil && id != "" {
			return id
		}
	}
	return ""
}

// UnmarshalJSON reads the fields and the kind-named id.
func (s *ServiceRef) UnmarshalJSON(raw []byte) error {
	type plain ServiceRef
	if err := json.Unmarshal(raw, (*plain)(s)); err != nil {
		return err
	}
	s.ID = firstID(raw)
	return nil
}

// Application is one Dokploy application (application.one).
type Application struct {
	ApplicationID string          `json:"applicationId"`
	Name          string          `json:"name"`
	AppName       string          `json:"appName"`
	Env           string          `json:"env"`
	BuildType     string          `json:"buildType"`  // dockerfile, heroku_buildpacks, paketo_buildpacks, nixpacks, static, railpack
	SourceType    string          `json:"sourceType"` // github, gitlab, bitbucket, gitea, git, docker, drop
	Repository    string          `json:"repository"`
	Owner         string          `json:"owner"`
	Branch        string          `json:"branch"`
	Dockerfile    string          `json:"dockerfile"`
	DockerImage   string          `json:"dockerImage"`
	Username      string          `json:"username"`
	Password      string          `json:"password"`
	RegistryURL   string          `json:"registryUrl"`
	ServerID      *string         `json:"serverId"`
	EnvironmentID string          `json:"environmentId"`
	Replicas      int             `json:"replicas"`
	MemoryLimit   *string         `json:"memoryLimit"` // bytes, as text
	CPULimit      *string         `json:"cpuLimit"`    // nano CPUs, as text
	Command       *string         `json:"command"`
	WatchPaths    []string        `json:"watchPaths"`
	HealthCheck   json.RawMessage `json:"healthCheckSwarm"`
	Domains       []Domain        `json:"domains"`
	Mounts        []Mount         `json:"mounts"`
}

// Compose is one Dokploy compose stack (compose.one).
type Compose struct {
	ComposeID     string   `json:"composeId"`
	Name          string   `json:"name"`
	AppName       string   `json:"appName"`
	Env           string   `json:"env"`
	ComposeType   string   `json:"composeType"` // docker-compose or stack
	SourceType    string   `json:"sourceType"`
	ServerID      *string  `json:"serverId"`
	EnvironmentID string   `json:"environmentId"`
	Domains       []Domain `json:"domains"`
	Mounts        []Mount  `json:"mounts"`
}

// Database is one Dokploy database of any engine (<engine>.one).
type Database struct {
	ID                   string  `json:"-"`
	Name                 string  `json:"name"`
	AppName              string  `json:"appName"`
	DatabaseName         string  `json:"databaseName"`
	DatabaseUser         string  `json:"databaseUser"`
	DatabasePassword     string  `json:"databasePassword"`
	DatabaseRootPassword string  `json:"databaseRootPassword"`
	DockerImage          string  `json:"dockerImage"`
	Env                  string  `json:"env"`
	ServerID             *string `json:"serverId"`
	EnvironmentID        string  `json:"environmentId"`
	Mounts               []Mount `json:"mounts"`
}

// UnmarshalJSON reads the fields and the engine-named id.
func (d *Database) UnmarshalJSON(raw []byte) error {
	type plain Database
	if err := json.Unmarshal(raw, (*plain)(d)); err != nil {
		return err
	}
	d.ID = firstID(raw)
	return nil
}

// Domain is one of a service's domains.
type Domain struct {
	Host               string  `json:"host"`
	Path               string  `json:"path"`
	Port               int     `json:"port"`
	HTTPS              bool    `json:"https"`
	ServiceName        *string `json:"serviceName"`
	CertificateType    string  `json:"certificateType"`
	CustomCertResolver *string `json:"customCertResolver"`
	InternalPath       *string `json:"internalPath"`
	StripPath          bool    `json:"stripPath"`
	Middlewares        *string `json:"middlewares"`
}

// Mount is one of a service's mounts.
type Mount struct {
	Type        string `json:"type"` // bind, volume or file
	HostPath    string `json:"hostPath"`
	VolumeName  string `json:"volumeName"`
	FilePath    string `json:"filePath"`
	Content     string `json:"content"`
	MountPath   string `json:"mountPath"`
	ServiceName string `json:"serviceName"` // the compose service, for a compose stack's mount
}

// Registry is a registry login Dokploy keeps.
type Registry struct {
	RegistryID  string `json:"registryId"`
	Name        string `json:"registryName"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	RegistryURL string `json:"registryUrl"`
}

// Schedule is a Dokploy schedule: a command run on a cron.
type Schedule struct {
	ScheduleID     string `json:"scheduleId"`
	Name           string `json:"name"`
	CronExpression string `json:"cronExpression"`
	Timezone       string `json:"timezone"`
	Command        string `json:"command"`
	ScheduleType   string `json:"scheduleType"` // application, compose, server, dokploy-server
	ServiceName    string `json:"serviceName"`
	// Enabled is nil from a Dokploy that does not say: it runs.
	Enabled *bool `json:"enabled"`
}

// Server is one of Dokploy's remote servers.
type Server struct {
	ServerID  string `json:"serverId"`
	Name      string `json:"name"`
	IPAddress string `json:"ipAddress"`
	Port      int    `json:"port"`
	Username  string `json:"username"`
}
