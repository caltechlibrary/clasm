package config

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad_MissingFileReturnsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "does-not-exist")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.Regions) != len(DefaultRegions) || cfg.Regions[0] != DefaultRegions[0] || cfg.Regions[1] != DefaultRegions[1] {
		t.Errorf("Regions = %v, want %v", cfg.Regions, DefaultRegions)
	}
}

func TestLoad_ValidFileSetsRegions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "awsops-config")
	content := "regions:\n  - us-east-1\n  - us-east-2\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing fixture: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"us-east-1", "us-east-2"}
	if len(cfg.Regions) != len(want) || cfg.Regions[0] != want[0] || cfg.Regions[1] != want[1] {
		t.Errorf("Regions = %v, want %v", cfg.Regions, want)
	}
}

func TestLoad_EmptyRegionsFallsBackToDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "awsops-config")
	// Valid YAML, but doesn't mention regions at all -- a config file
	// only needs to state what it's actually overriding.
	content := "# no settings yet\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing fixture: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.Regions) != len(DefaultRegions) || cfg.Regions[0] != DefaultRegions[0] {
		t.Errorf("Regions = %v, want default %v", cfg.Regions, DefaultRegions)
	}
}

func TestLoad_MalformedYAMLReturnsError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "awsops-config")
	content := "regions: [this is not valid yaml\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing fixture: %v", err)
	}

	_, err := Load(path)
	if err == nil {
		t.Fatal("expected an error for malformed YAML")
	}
}

func TestLoad_ParsesBackupDirectories(t *testing.T) {
	path := filepath.Join(t.TempDir(), "awsops-config")
	content := "backup_directories:\n" +
		"  - pattern: \"rdm-*\"\n" +
		"    directory: /opt/rdm_sql_backups\n" +
		"  - pattern: \"newt-*\"\n" +
		"    directory: /opt/newt/backups\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing fixture: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []BackupDirectoryRule{
		{Pattern: "rdm-*", Directory: "/opt/rdm_sql_backups"},
		{Pattern: "newt-*", Directory: "/opt/newt/backups"},
	}
	if len(cfg.BackupDirectories) != len(want) || cfg.BackupDirectories[0] != want[0] || cfg.BackupDirectories[1] != want[1] {
		t.Errorf("BackupDirectories = %v, want %v", cfg.BackupDirectories, want)
	}
}

func TestLoad_ParsesOpenSearchBackupDirectories(t *testing.T) {
	path := filepath.Join(t.TempDir(), "awsops-config")
	content := "opensearch_backup_directories:\n" +
		"  - pattern: \"rdm-*\"\n" +
		"    directory: /opt/rdm_opensearch_backups\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing fixture: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []BackupDirectoryRule{{Pattern: "rdm-*", Directory: "/opt/rdm_opensearch_backups"}}
	if len(cfg.OpenSearchBackupDirectories) != len(want) || cfg.OpenSearchBackupDirectories[0] != want[0] {
		t.Errorf("OpenSearchBackupDirectories = %v, want %v", cfg.OpenSearchBackupDirectories, want)
	}
}

func TestLoad_MissingFileReturnsDefaultOriginTag(t *testing.T) {
	path := filepath.Join(t.TempDir(), "does-not-exist")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.OriginTag.Key != DefaultOriginTagKey {
		t.Errorf("OriginTag.Key = %q, want default %q", cfg.OriginTag.Key, DefaultOriginTagKey)
	}
	if cfg.OriginTag.DLDValue != "" {
		t.Errorf("OriginTag.DLDValue = %q, want empty (unset) until the operator configures a real vocabulary", cfg.OriginTag.DLDValue)
	}
}

func TestLoad_ParsesOriginTag(t *testing.T) {
	path := filepath.Join(t.TempDir(), "awsops-config")
	content := "origin_tag:\n  key: \"Owner\"\n  dld_value: \"DLD\"\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing fixture: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.OriginTag.Key != "Owner" {
		t.Errorf("OriginTag.Key = %q, want %q", cfg.OriginTag.Key, "Owner")
	}
	if cfg.OriginTag.DLDValue != "DLD" {
		t.Errorf("OriginTag.DLDValue = %q, want %q", cfg.OriginTag.DLDValue, "DLD")
	}
}

func TestLoad_OriginTagKeyEmptyFallsBackToDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "awsops-config")
	// dld_value set, but key deliberately omitted -- each field defaults
	// independently, matching Regions/BackupDirectories' existing
	// per-field-default behavior, not all-or-nothing.
	content := "origin_tag:\n  dld_value: \"DLD\"\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing fixture: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.OriginTag.Key != DefaultOriginTagKey {
		t.Errorf("OriginTag.Key = %q, want default %q", cfg.OriginTag.Key, DefaultOriginTagKey)
	}
	if cfg.OriginTag.DLDValue != "DLD" {
		t.Errorf("OriginTag.DLDValue = %q, want %q", cfg.OriginTag.DLDValue, "DLD")
	}
}

func TestBackupDirectoryFor_MatchesGlobPattern(t *testing.T) {
	rules := []BackupDirectoryRule{
		{Pattern: "rdm-*", Directory: "/opt/rdm_sql_backups"},
	}
	got := BackupDirectoryFor(rules, "rdm-prod-01")
	if got != "/opt/rdm_sql_backups" {
		t.Errorf("got %q, want %q", got, "/opt/rdm_sql_backups")
	}
}

func TestBackupDirectoryFor_FirstMatchWins(t *testing.T) {
	rules := []BackupDirectoryRule{
		{Pattern: "rdm-*", Directory: "/opt/rdm_sql_backups"},
		{Pattern: "*", Directory: "/opt/catch-all"},
	}
	got := BackupDirectoryFor(rules, "rdm-prod-01")
	if got != "/opt/rdm_sql_backups" {
		t.Errorf("got %q, want the first matching rule's directory %q", got, "/opt/rdm_sql_backups")
	}
}

func TestBackupDirectoryFor_NoMatchReturnsEmpty(t *testing.T) {
	rules := []BackupDirectoryRule{
		{Pattern: "rdm-*", Directory: "/opt/rdm_sql_backups"},
	}
	got := BackupDirectoryFor(rules, "newt-machine-test")
	if got != "" {
		t.Errorf("got %q, want empty string for no match", got)
	}
}

func TestBackupDirectoryFor_EmptyNameReturnsEmpty(t *testing.T) {
	rules := []BackupDirectoryRule{
		{Pattern: "*", Directory: "/opt/catch-all"},
	}
	got := BackupDirectoryFor(rules, "")
	if got != "" {
		t.Errorf("got %q, want empty string for an untagged (nameless) instance", got)
	}
}

func TestSave_RoundTripsThroughLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clasm-config")
	cfg := Config{
		Regions:           []string{"us-east-1", "us-east-2"},
		BackupDirectories: []BackupDirectoryRule{{Pattern: "rdm-*", Directory: "/opt/rdm_sql_backups"}},
		OriginTag:         OriginTagConfig{Key: "Origin", DLDValue: "DLD"},

		CloudInitExtractionSecurityGroups: map[string]string{"us-west-2": "sg-0123456789abcdef0", "us-west-1": "sg-0fedcba9876543210"},
	}

	if err := Save(path, cfg); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error loading saved config: %v", err)
	}
	if len(got.Regions) != 2 || got.Regions[0] != "us-east-1" || got.Regions[1] != "us-east-2" {
		t.Errorf("Regions = %v, want %v", got.Regions, cfg.Regions)
	}
	if len(got.BackupDirectories) != 1 || got.BackupDirectories[0] != cfg.BackupDirectories[0] {
		t.Errorf("BackupDirectories = %v, want %v", got.BackupDirectories, cfg.BackupDirectories)
	}
	if got.OriginTag != cfg.OriginTag {
		t.Errorf("OriginTag = %v, want %v", got.OriginTag, cfg.OriginTag)
	}
	if !maps.Equal(got.CloudInitExtractionSecurityGroups, cfg.CloudInitExtractionSecurityGroups) {
		t.Errorf("CloudInitExtractionSecurityGroups = %v, want it round-tripped", got.CloudInitExtractionSecurityGroups)
	}
}

func TestExtractionSecurityGroupFor(t *testing.T) {
	cfg := Config{CloudInitExtractionSecurityGroups: map[string]string{"us-west-2": "sg-aaa"}}
	if got := cfg.ExtractionSecurityGroupFor("us-west-2"); got != "sg-aaa" {
		t.Errorf("configured region = %q, want sg-aaa", got)
	}
	// Security group IDs belong to one region, so another region must not
	// inherit this one's.
	if got := cfg.ExtractionSecurityGroupFor("us-west-1"); got != "" {
		t.Errorf("unconfigured region = %q, want empty (the VPC default)", got)
	}
	if got := (Config{}).ExtractionSecurityGroupFor("us-west-2"); got != "" {
		t.Errorf("nil map = %q, want empty", got)
	}
}

func TestSave_WritesReadablePermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clasm-config")
	if err := Save(path, Config{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("unexpected error stat-ing saved file: %v", err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Errorf("permissions = %v, want 0644", info.Mode().Perm())
	}
}

func TestSave_UnwritablePathErrors(t *testing.T) {
	// A path inside a nonexistent directory can never be created by
	// os.WriteFile -- confirms Save surfaces the error rather than
	// silently swallowing it.
	path := filepath.Join(t.TempDir(), "does-not-exist", "clasm-config")
	if err := Save(path, Config{}); err == nil {
		t.Fatal("expected an error for an unwritable path")
	}
}

func TestLoad_ParsesRDMPostgresConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "awsops-config")
	content := "rdm_postgres_config:\n" +
		"  - pattern: \"caltechauthors\"\n" +
		"    container_name: \"caltechauthors-db-1\"\n" +
		"    db_name: \"caltechauthors\"\n" +
		"    db_user: \"caltechauthors\"\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing fixture: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []RDMPostgresRule{
		{Pattern: "caltechauthors", ContainerName: "caltechauthors-db-1", DBName: "caltechauthors", DBUser: "caltechauthors"},
	}
	if len(cfg.RDMPostgresConfig) != len(want) || cfg.RDMPostgresConfig[0] != want[0] {
		t.Errorf("RDMPostgresConfig = %v, want %v", cfg.RDMPostgresConfig, want)
	}
}

func TestRDMPostgresConfigFor_MatchesGlobPattern(t *testing.T) {
	rules := []RDMPostgresRule{
		{Pattern: "caltechauthors", ContainerName: "caltechauthors-db-1", DBName: "caltechauthors", DBUser: "caltechauthors"},
	}
	containerName, dbName, dbUser := RDMPostgresConfigFor(rules, "caltechauthors", "caltechauthors")
	if containerName != "caltechauthors-db-1" || dbName != "caltechauthors" || dbUser != "caltechauthors" {
		t.Errorf("got (%q, %q, %q), want (%q, %q, %q)", containerName, dbName, dbUser, "caltechauthors-db-1", "caltechauthors", "caltechauthors")
	}
}

func TestRDMPostgresConfigFor_BlankDBFieldsFallBackToFallbackIdentifier(t *testing.T) {
	rules := []RDMPostgresRule{
		{Pattern: "caltechauthors", ContainerName: "caltechauthors-db-1"},
	}
	containerName, dbName, dbUser := RDMPostgresConfigFor(rules, "caltechauthors", "caltechauthors")
	if containerName != "caltechauthors-db-1" {
		t.Errorf("containerName = %q, want %q", containerName, "caltechauthors-db-1")
	}
	if dbName != "caltechauthors" || dbUser != "caltechauthors" {
		t.Errorf("dbName/dbUser = %q/%q, want both to fall back to the fallback identifier %q", dbName, dbUser, "caltechauthors")
	}
}

// TestRDMPostgresConfigFor_FallbackIdentifierIsIndependentOfMatchName
// reproduces the real 2026-07-29 CaltechAUTHORS incident directly:
// instanceName (used for Pattern matching, e.g. an EC2 Name tag) can
// differ from the identifier that should actually back-fill dbName/
// dbUser (e.g. a Project tag) -- caltechauthors-db-1's own EC2 Name tag
// is literally "newauthors", while its Project tag is "caltechauthors".
func TestRDMPostgresConfigFor_FallbackIdentifierIsIndependentOfMatchName(t *testing.T) {
	containerName, dbName, dbUser := RDMPostgresConfigFor(nil, "newauthors", "caltechauthors")
	if containerName != "" {
		t.Errorf("containerName = %q, want empty (no rule at all)", containerName)
	}
	if dbName != "caltechauthors" || dbUser != "caltechauthors" {
		t.Errorf("dbName/dbUser = %q/%q, want both to use the fallback identifier %q, not the match name %q", dbName, dbUser, "caltechauthors", "newauthors")
	}
}

func TestRDMPostgresConfigFor_NoMatchFallsBackForDBFieldsOnlyNotContainer(t *testing.T) {
	rules := []RDMPostgresRule{
		{Pattern: "caltechdata", ContainerName: "caltechdata-db-1"},
	}
	containerName, dbName, dbUser := RDMPostgresConfigFor(rules, "caltechauthors", "caltechauthors")
	if containerName != "" {
		t.Errorf("containerName = %q, want empty -- container name is never assumed, only discovered", containerName)
	}
	if dbName != "caltechauthors" || dbUser != "caltechauthors" {
		t.Errorf("dbName/dbUser = %q/%q, want both to fall back to instanceName %q on no match", dbName, dbUser, "caltechauthors")
	}
}

func TestUpsertRDMPostgresRule_UpdatesExistingPatternPreservingDBFields(t *testing.T) {
	rules := []RDMPostgresRule{
		{Pattern: "caltechauthors", ContainerName: "caltechauthors_db_1", DBName: "custom_db", DBUser: "custom_user"},
	}
	got := UpsertRDMPostgresRule(rules, "caltechauthors", "caltechauthors-db-1")
	want := []RDMPostgresRule{
		{Pattern: "caltechauthors", ContainerName: "caltechauthors-db-1", DBName: "custom_db", DBUser: "custom_user"},
	}
	if len(got) != 1 || got[0] != want[0] {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestUpsertRDMPostgresRule_AppendsNewRuleWhenPatternDoesNotExist(t *testing.T) {
	rules := []RDMPostgresRule{
		{Pattern: "caltechdata", ContainerName: "caltechdata-db-1"},
	}
	got := UpsertRDMPostgresRule(rules, "caltechauthors", "caltechauthors-db-1")
	if len(got) != 2 {
		t.Fatalf("len(got) = %d, want 2", len(got))
	}
	if got[0] != rules[0] {
		t.Errorf("existing rule was modified: got[0] = %v, want unchanged %v", got[0], rules[0])
	}
	want := RDMPostgresRule{Pattern: "caltechauthors", ContainerName: "caltechauthors-db-1"}
	if got[1] != want {
		t.Errorf("got[1] = %v, want %v", got[1], want)
	}
}

func TestUpsertRDMPostgresRule_NoChangeReturnsEquivalentSlice(t *testing.T) {
	rules := []RDMPostgresRule{
		{Pattern: "caltechauthors", ContainerName: "caltechauthors-db-1", DBName: "caltechauthors", DBUser: "caltechauthors"},
	}
	got := UpsertRDMPostgresRule(rules, "caltechauthors", "caltechauthors-db-1")
	if len(got) != 1 || got[0] != rules[0] {
		t.Errorf("got %v, want unchanged %v", got, rules)
	}
}

func TestDefaultPath_ReturnsHomeDirClasm(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	got := DefaultPath()
	want := filepath.Join(home, ".clasm")
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A directory at the config path is not a config file. The stock installer
// used to leave an empty ~/.clasm directory behind, and every command then
// failed with "is a directory" (datawork, 2026-11-18, two weeks of failed
// backups). The directory is harmless, so Load treats it as "no config".
func TestLoad_DirectoryAtPathReturnsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".clasm")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load of a directory returned %v, want defaults and no error", err)
	}
	if !maps.Equal(sliceSet(cfg.Regions), sliceSet(DefaultRegions)) {
		t.Errorf("Regions = %v, want the defaults %v", cfg.Regions, DefaultRegions)
	}
	if cfg.OriginTag.Key != DefaultOriginTagKey {
		t.Errorf("OriginTag.Key = %q, want %q", cfg.OriginTag.Key, DefaultOriginTagKey)
	}
}

func TestLoad_NonEmptyDirectoryAlsoReturnsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".clasm")
	if err := os.MkdirAll(filepath.Join(path, "installer"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err != nil {
		t.Fatalf("Load of a non-empty directory returned %v, want no error", err)
	}
}

func sliceSet(s []string) map[string]bool {
	m := map[string]bool{}
	for _, v := range s {
		m[v] = true
	}
	return m
}

func TestPathWarning(t *testing.T) {
	dir := t.TempDir()

	asDir := filepath.Join(dir, "adir")
	if err := os.Mkdir(asDir, 0o755); err != nil {
		t.Fatal(err)
	}
	got := PathWarning(asDir)
	if got == "" {
		t.Fatal("PathWarning for a directory is empty, want a message")
	}
	for _, want := range []string{asDir, "directory", "rmdir"} {
		if !strings.Contains(got, want) {
			t.Errorf("PathWarning = %q, want it to contain %q", got, want)
		}
	}

	asFile := filepath.Join(dir, "afile")
	if err := os.WriteFile(asFile, []byte("regions: [us-west-2]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := PathWarning(asFile); got != "" {
		t.Errorf("PathWarning for a config file = %q, want empty", got)
	}
	if got := PathWarning(filepath.Join(dir, "missing")); got != "" {
		t.Errorf("PathWarning for a missing path = %q, want empty", got)
	}
}

// Save must not fail for the user whose installer left the empty directory:
// the Configure menu's Save would otherwise say "is a directory". An EMPTY
// directory is replaced by the file; a directory with anything in it is never
// touched.
func TestSave_ReplacesAnEmptyDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".clasm")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := Config{Regions: []string{"us-east-2"}}

	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save over an empty directory returned %v", err)
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		t.Fatalf("path should now be a file: info=%v err=%v", info, err)
	}
	got, err := Load(path)
	if err != nil || len(got.Regions) != 1 || got.Regions[0] != "us-east-2" {
		t.Errorf("round trip: regions=%v err=%v", got.Regions, err)
	}
}

func TestSave_NeverRemovesANonEmptyDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".clasm")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(path, "keepme")
	if err := os.WriteFile(keep, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := Save(path, Config{}); err == nil {
		t.Error("Save over a non-empty directory returned nil, want an error")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("the directory's contents were touched: %v", err)
	}
}
