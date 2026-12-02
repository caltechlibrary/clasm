// Package config loads clasm' own operational settings -- never AWS
// credentials or profile selection, which remain entirely the AWS SDK's
// responsibility via its standard chain (~/.aws/credentials,
// ~/.aws/config, environment variables, SSO) -- from an optional YAML
// file at ~/.clasm. See DESIGN.md, "Configuration", and DECISIONS.md,
// "Add a ~/.awsops YAML config file for awsops' own operational
// settings".
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// DefaultRegions is used when no config file exists, or one exists but
// doesn't set Regions -- see DECISIONS.md, "Narrow configured regions
// to us-west-1/us-west-2".
var DefaultRegions = []string{"us-west-1", "us-west-2"}

// DefaultOriginTagKey is used when no config file exists, or one exists
// but doesn't set origin_tag.key -- see DESIGN.md, "New Configuration:
// origin_tag". There is deliberately no default for DLDValue: which tag
// value means "DLD-owned" isn't decided yet, so it stays empty until an
// operator configures it (see DECISIONS.md, "IAM Profile & Role
// Management: Origin tag revision...").
const DefaultOriginTagKey = "Origin"

// Config is clasm' own settings, loaded from an optional YAML file.
// One field per setting; a new setting is added here, given a default
// below, and wired into whatever consumes it -- no versioning or
// migration machinery, appropriate for a single-operator-maintained
// local dotfile.
type Config struct {
	// ConfigVersion is the schema version of the file (DR-0206). A file with no
	// version is version 1; Save always writes CurrentVersion.
	ConfigVersion int `yaml:"config_version"`
	// WrittenBy names the program and release that last saved the file, such as
	// "clasm 0.0.13". It is informational: nothing reads it to decide anything
	// (DR-0206).
	WrittenBy         string                `yaml:"written_by,omitempty"`
	Regions           []string              `yaml:"regions"`
	BackupDirectories []BackupDirectoryRule `yaml:"backup_directories"`
	OriginTag         OriginTagConfig       `yaml:"origin_tag"`
	// RDMPostgresConfig holds per-instance Postgres container/database
	// identity for Run SQL Backup and Restore SQL Backup (DESIGN.md,
	// "New Configuration: rdm_postgres_config"). Populated by
	// discovery-and-save (ContainerName is never assumed, only
	// discovered live via `docker ps` and reconciled here every run),
	// but still hand-editable via the Configure clasm domain for any
	// instance customized beyond Invenio RDM's shipped defaults.
	RDMPostgresConfig []RDMPostgresRule `yaml:"rdm_postgres_config"`
	// OpenSearchBackupDirectories is Archive OpenSearch Snapshot to S3's
	// own per-instance default directory rules (DESIGN.md, "Archive
	// OpenSearch Snapshot to S3"; PLAN.md Phase 20.49) -- same
	// BackupDirectoryRule type and BackupDirectoryFor resolver
	// BackupDirectories already uses, kept as a second, independent slice
	// since an instance's SQL and OpenSearch backup directories are
	// unrelated paths.
	OpenSearchBackupDirectories []BackupDirectoryRule `yaml:"opensearch_backup_directories"`
	// CloudInitExtractionSecurityGroups maps a region to the ID of an existing
	// security group for the disposable instance that reads an AMI's cloud-init
	// there. It must allow outbound HTTPS, or the instance's SSM agent cannot
	// register and the extraction times out. A region with no entry uses the VPC's
	// default group, which fails in any account whose default group has no
	// outbound rules (found 2026-09-30). A map, not one ID, because a security
	// group belongs to one region's VPC.
	CloudInitExtractionSecurityGroups map[string]string `yaml:"cloud_init_extraction_security_groups,omitempty"`
}

// ExtractionSecurityGroupFor returns the configured extraction security group
// for region, or "" (use the VPC default) when there is none.
func (c Config) ExtractionSecurityGroupFor(region string) string {
	return c.CloudInitExtractionSecurityGroups[region]
}

// OriginTagConfig names the tag clasm treats as the IAM
// categorization convention (DESIGN.md, "IAM Profile & Role Management
// Domain") -- neither the tag key nor which value means "DLD-owned" is
// hardcoded, since this team's actual vocabulary isn't decided yet.
type OriginTagConfig struct {
	Key      string `yaml:"key" json:"key"`
	DLDValue string `yaml:"dld_value" json:"dld_value"`
}

// BackupDirectoryRule maps a glob-style pattern (path.Match syntax: *,
// ?, [...]), matched against an instance's Name tag, to the backup
// directory Backup Archive & Trim (DESIGN.md, Feature 11) should
// default to for matching instances -- e.g. RDM instances and some
// other service's instances keep their backups in different
// directories, and typing the right path from memory every run invites
// mistakes.
type BackupDirectoryRule struct {
	Host      string `yaml:"host,omitempty" json:"host,omitempty"`
	Pattern   string `yaml:"pattern" json:"pattern"`
	Directory string `yaml:"directory" json:"directory"`
}

// BackupDirectoryFor returns the Directory of the first rule in rules
// whose Pattern matches instanceName, checked in list order -- or "" if
// none match, instanceName is empty (an untagged instance has nothing
// to match), or a malformed pattern errors out of path.Match (treated
// the same as no match, not a fatal error, since a typo'd pattern
// should degrade to the ordinary prompt, not crash the workflow).
func BackupDirectoryFor(rules []BackupDirectoryRule, instanceName string) string {
	return BackupDirectoryForHost(rules, HostAWS, instanceName)
}

// RDMPostgresRule maps a glob-style pattern (path.Match syntax, matched
// against an instance's Name tag) to the Postgres container/database
// identity Run SQL Backup and Restore SQL Backup should use for matching
// instances (DESIGN.md, "New Configuration: rdm_postgres_config"). Same
// shape/semantics as BackupDirectoryRule, with three overridable fields
// instead of one. ContainerName is only ever set by discovery-and-save
// (see internal/workflow/rdm_postgres_config.go) or a manual edit --
// RDMPostgresConfigFor never invents a default for it, unlike DBName/
// DBUser, which fall back to the instance's own Name tag.
type RDMPostgresRule struct {
	Host          string `yaml:"host,omitempty" json:"host,omitempty"`
	Pattern       string `yaml:"pattern" json:"pattern"`
	ContainerName string `yaml:"container_name" json:"container_name"`
	DBName        string `yaml:"db_name" json:"db_name"`
	DBUser        string `yaml:"db_user" json:"db_user"`
}

// RDMPostgresConfigFor returns the resolved (containerName, dbName,
// dbUser) for instanceName: the first rule in rules whose Pattern
// matches, checked in list order (first-match-wins, same semantics as
// BackupDirectoryFor), with dbName/dbUser each independently falling
// back to fallbackIdentifier if left blank in the matched rule -- or if
// no rule matches at all. fallbackIdentifier is deliberately a separate
// parameter from instanceName (the Pattern-matching key, an EC2 Name
// tag, same convention as BackupDirectoryFor) -- confirmed via a real
// incident (2026-07-29, DECISIONS.md, "Default db_name/db_user to the
// instance's Project tag...") that an instance's Name tag can be a
// legacy/historical label unrelated to its actual RDM project shortname,
// while a separate Project tag holds the reliable value; callers pass
// that here, not instanceName again. containerName has no such
// fallback: it's blank ("") whenever no rule matches or the matched rule
// leaves it blank, since a container name is never safe to assume, only
// to discover (DECISIONS.md, "RDM Postgres container/DB naming:
// discover via docker ps every run, reconcile with rdm_postgres_config").
func RDMPostgresConfigFor(rules []RDMPostgresRule, instanceName, fallbackIdentifier string) (containerName, dbName, dbUser string) {
	return RDMPostgresConfigForHost(rules, HostAWS, instanceName, fallbackIdentifier)
}

// UpsertRDMPostgresRule updates the ContainerName of the existing rule
// in rules whose Pattern exactly equals pattern (preserving that rule's
// DBName/DBUser untouched), or appends a new rule if none matches --
// matching by exact string equality, not path.Match, since pattern here
// is always the specific value a caller resolved a rule for (typically
// an instance's own Name), not a glob to test against. Returns a new
// slice; if containerName already equals the existing rule's
// ContainerName, the returned slice is equal in value to rules, so
// callers can cheaply tell whether a save is actually needed.
func UpsertRDMPostgresRule(rules []RDMPostgresRule, pattern, containerName string) []RDMPostgresRule {
	return UpsertRDMPostgresRuleForHost(rules, HostAWS, pattern, containerName)
}

// Save marshals cfg to YAML and writes it to path (0644 -- no secrets
// live in this file, unlike the 0600 private-key convention
// create_key_pair.go uses). Used by the Configure clasm domain
// (DESIGN.md, "Configure clasm Domain") to persist edits made against an
// in-memory working copy; round-trips through yaml.v3, so any
// hand-written comments in an existing file are lost once Save writes
// it.
func Save(path string, cfg Config) error {
	cfg.ConfigVersion = CurrentVersion
	cfg.WrittenBy = Writer
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshaling config: %w", err)
	}
	// An EMPTY directory at the path (the leftover of an older installer) is
	// replaced by the file. os.Remove removes a directory only when it is
	// empty, so anything in it is never touched and Save then fails as before.
	if isDir(path) {
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("writing %s: it is a directory that is not empty; move its contents away first: %w", path, err)
		}
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}

// DefaultPath returns ~/.clasm, falling back to a cwd-relative
// ".clasm" if the home directory can't be resolved, matching this
// project's existing sshKeyDir() fallback pattern (internal/workflow/
// create_key_pair.go) rather than failing the whole program over it.
func DefaultPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".clasm"
	}
	return filepath.Join(home, ".clasm")
}

// Load reads and parses the YAML config file at path. A missing file is
// not an error -- the config file is entirely optional, and built-in
// defaults apply. A malformed file is a real error: a botched config
// silently ignored could mask a real mistake (e.g. a typo'd region)
// behind confusing "why isn't my region showing up" behavior. A field
// left unset in an otherwise-valid file falls back to its own default
// independently, not all-or-nothing.
func Load(path string) (Config, error) {
	cfg := Config{Regions: DefaultRegions, OriginTag: OriginTagConfig{Key: DefaultOriginTagKey}, ConfigVersion: CurrentVersion}

	// A directory is not a config file. Older installers left an empty
	// ~/.clasm directory behind, and reading it failed every command with
	// "is a directory" (2026-11-18). It is harmless: use the defaults, and let
	// the caller say so (PathWarning).
	if isDir(path) {
		return cfg, nil
	}

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("reading %s: %w", path, err)
	}

	var probe struct {
		Version int `yaml:"config_version"`
	}
	if err := yaml.Unmarshal(data, &probe); err != nil {
		return Config{}, fmt.Errorf("parsing %s: %w", path, err)
	}
	if probe.Version > CurrentVersion {
		return Config{}, fmt.Errorf("%w: %s has config_version %d and this program understands up to %d; update clasm and clmpm on this machine before using it", ErrNewerConfig, path, probe.Version, CurrentVersion)
	}
	cfg.ConfigVersion = 1
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parsing %s: %w", path, err)
	}
	if err := validateHosts(path, cfg); err != nil {
		return Config{}, err
	}
	if len(cfg.Regions) == 0 {
		cfg.Regions = DefaultRegions
	}
	if cfg.OriginTag.Key == "" {
		cfg.OriginTag.Key = DefaultOriginTagKey
	}
	return cfg, nil
}

// isDir reports whether path exists and is a directory.
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// PathWarning returns a one-line message when path is a directory, or "" when
// it is a file or does not exist. Callers print it once at startup. Load
// carries on with the defaults for a directory, so without this the user
// would not learn why their config (if they have one elsewhere) is ignored.
func PathWarning(path string) string {
	if !isDir(path) {
		return ""
	}
	return fmt.Sprintf("warning: %s is a directory, not a config file; using the built-in defaults (an installer older than v0.0.14 leaves an empty one: remove it with `rmdir %s`)", path, path)
}
