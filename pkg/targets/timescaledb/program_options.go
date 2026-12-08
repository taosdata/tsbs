package timescaledb

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Loading option vars:
type LoadingOptions struct {
	PostgresConnect string `yaml:"postgres" mapstructure:"postgres"`
	Host            string `yaml:"host"`
	User            string
	Pass            string
	Port            string
	ConnDB          string `yaml:"admin-db-name" mapstructure:"admin-db-name"`

	UseHypertable bool `yaml:"use-hypertable" mapstructure:"use-hypertable"`
	LogBatches    bool `yaml:"log-batches" mapstructure:"log-batches"`
	UseJSON       bool `yaml:"use-jsonb-tags" mapstructure:"use-jsonb-tags"`
	InTableTag    bool `yaml:"in-table-partition-tag" mapstructure:"in-table-partition-tag"`

	NumberPartitions  int           `yaml:"partitions" mapstructure:"partitions"`
	PartitionColumn   string        `yaml:"partition-column" mapstructure:"partition-column"`
	ReplicationFactor int           `yaml:"replication-factor" mapstructure:"replication-factor"`
	ChunkTime         time.Duration `yaml:"chunk-time" mapstructure:"chunk-time"`

	TimeIndex          bool   `yaml:"time-index" mapstructure:"time-index"`
	TimePartitionIndex bool   `yaml:"time-partition-index" mapstructure:"time-partition-index"`
	PartitionIndex     bool   `yaml:"partition-index" mapstructure:"partition-index"`
	FieldIndex         string `yaml:"field-index" mapstructure:"field-index"`
	FieldIndexCount    int    `yaml:"field-index-count" mapstructure:"field-index-count"`

	ProfileFile          string `yaml:"write-profile" mapstructure:"write-profile"`
	ReplicationStatsFile string `yaml:"write-replication-stats" mapstructure:"write-replication-stats"`

	CreateMetricsTable bool     `yaml:"create-metrics-table" mapstructure:"create-metrics-table"`
	ForceTextFormat    bool     `yaml:"force-text-format" mapstructure:"force-text-format"`
	TagColumnTypes     []string `yaml:",omitempty" mapstructure:",omitempty"`
	UseInsert          bool     `yaml:"use-insert" mapstructure:"use-insert"`
}

// connectStringPair is one keyword/value pair of a libpq-style connection
// string. raw keeps the original text so unrelated options round-trip
// unchanged.
type connectStringPair struct {
	key   string
	value string
	raw   string
}

func isConnectStringSpace(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\r', '\v', '\f':
		return true
	}
	return false
}

// splitConnectString tokenizes a keyword/value connection string following the
// libpq syntax accepted by pgx: whitespace separates pairs, values may be
// single quoted with backslash escapes, and whitespace may surround '='. Text
// that is not a complete pair is kept verbatim as a final token.
func splitConnectString(s string) []connectStringPair {
	var pairs []connectStringPair
	i, n := 0, len(s)
	for i < n {
		for i < n && isConnectStringSpace(s[i]) {
			i++
		}
		if i >= n {
			break
		}
		start := i
		for i < n && s[i] != '=' && !isConnectStringSpace(s[i]) {
			i++
		}
		key := s[start:i]
		for i < n && isConnectStringSpace(s[i]) {
			i++
		}
		if i >= n || s[i] != '=' {
			pairs = append(pairs, connectStringPair{raw: s[start:]})
			return pairs
		}
		i++
		for i < n && isConnectStringSpace(s[i]) {
			i++
		}
		var value string
		if i < n && s[i] == '\'' {
			i++
			var b strings.Builder
			for i < n {
				if s[i] == '\\' && i+1 < n {
					i++
					b.WriteByte(s[i])
					i++
					continue
				}
				if s[i] == '\'' {
					i++
					break
				}
				b.WriteByte(s[i])
				i++
			}
			value = b.String()
		} else {
			valueStart := i
			for i < n {
				if isConnectStringSpace(s[i]) {
					break
				}
				if s[i] == '\\' && i+1 < n {
					// pgx skips the byte after a backslash, so an escaped space
					// does not terminate the value.
					i++
				}
				i++
			}
			value = s[valueStart:i]
		}
		pairs = append(pairs, connectStringPair{key: key, value: value, raw: s[start:i]})
	}
	return pairs
}

// NormalizeConnectString translates the pgx v4-only connection option
// statement_cache_mode to its pgx v5 equivalent. pgx v5 no longer consumes
// statement_cache_mode and would send it to PostgreSQL as a runtime parameter,
// which the server rejects. statement_cache_capacity is still consumed by pgx
// v5 and is preserved unchanged.
//
// pgx v4 sized its single statement cache with statement_cache_capacity, which
// in describe mode was the description cache. pgx v5 splits the capacity in
// two: statement_cache_capacity only sizes the statement cache, while
// cache_describe reads description_cache_capacity (default 512). Therefore an
// automatically migrated describe configuration carries its legacy positive
// capacity over to description_cache_capacity, unless one is already set, so
// the effective description cache size does not silently change.
func NormalizeConnectString(s string) string {
	mode := ""
	capacity, capacitySet := int64(0), false
	explicitMode := false
	descriptionCapacitySet := false
	out := make([]string, 0, 5)
	for _, pair := range splitConnectString(s) {
		switch strings.ToLower(pair.key) {
		case "statement_cache_mode":
			mode = strings.ToLower(strings.TrimSpace(pair.value))
			continue
		case "statement_cache_capacity":
			// pgx parses the capacity with strconv.ParseInt and only builds the
			// statement cache when it is greater than zero, so "+0", "00" and
			// negative values disable caching exactly like "0".
			if n, err := strconv.ParseInt(strings.TrimSpace(pair.value), 10, 32); err == nil {
				capacity, capacitySet = n, true
			}
			out = append(out, "statement_cache_capacity="+pair.value)
			continue
		case "description_cache_capacity":
			// An explicit pgx v5 capacity is authoritative; keep it verbatim.
			descriptionCapacitySet = true
		case "default_query_exec_mode":
			explicitMode = true
		}
		out = append(out, pair.raw)
	}
	// An explicit pgx v5 option wins; just drop the legacy mode key.
	if explicitMode {
		return strings.Join(out, " ")
	}
	newMode := ""
	switch {
	case capacitySet && capacity <= 0:
		// A non-positive capacity disabled the statement cache in pgx v4; pgx
		// v5 also disables the cache but still defaults to cache_statement,
		// which fails at query time. Use the nearest uncached mode.
		newMode = "describe_exec"
	case mode != "":
		newMode = map[string]string{
			"prepare":  "cache_statement",
			"describe": "cache_describe",
			"exec":     "exec",
		}[mode]
	}
	if newMode != "" {
		out = append(out, "default_query_exec_mode="+newMode)
	}
	// In pgx v4 statement_cache_capacity also sized the describe cache. When a
	// describe mode is migrated and no pgx v5 description capacity was given,
	// keep the effective cache size by translating the legacy positive value.
	if newMode == "cache_describe" && capacitySet && capacity > 0 && !descriptionCapacitySet {
		out = append(out, "description_cache_capacity="+strconv.FormatInt(capacity, 10))
	}
	return strings.Join(out, " ")
}

func (o *LoadingOptions) GetConnectString(dbName string) string {
	// User might be passing in host=hostname the connect string out of habit which may override the
	// multi host configuration. Same for dbname= and user=. This sanitizes that.
	re := regexp.MustCompile(`(host|dbname|user)=\S*\b`)
	connectString := strings.TrimSpace(re.ReplaceAllString(NormalizeConnectString(o.PostgresConnect), ""))
	connectString = fmt.Sprintf("host=%s dbname=%s user=%s %s", o.Host, dbName, o.User, connectString)

	// For optional parameters, ensure they exist then interpolate them into the connectString
	if len(o.Port) > 0 {
		connectString = fmt.Sprintf("%s port=%s", connectString, o.Port)
	}
	if len(o.Pass) > 0 {
		connectString = fmt.Sprintf("%s password=%s", connectString, o.Pass)
	}

	if o.ForceTextFormat {
		// we assume we're using pq driver
		connectString = fmt.Sprintf("%s disable_prepared_binary_result=yes binary_parameters=no", connectString)
	}

	return connectString
}
