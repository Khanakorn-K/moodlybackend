package repositoriesimpl

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"moodly/internal/domain/entities"

	"github.com/redis/go-redis/v9"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"
)

// miniRedis is a minimal in-memory RESP2 server for testing go-redis via net.Pipe().
type miniRedis struct {
	mu     sync.Mutex
	data   map[string]miniRedisEntry
	closed bool
}

type miniRedisEntry struct {
	val string
	exp time.Time
}

func startMiniRedis(t *testing.T) (*miniRedis, *redis.Client) {
	t.Helper()
	m := &miniRedis{
		data: make(map[string]miniRedisEntry),
	}

	client := redis.NewClient(&redis.Options{
		Addr:     "in-memory",
		Protocol: 2,
		Dialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			m.mu.Lock()
			closed := m.closed
			m.mu.Unlock()
			if closed {
				return nil, errors.New("server closed")
			}
			c1, c2 := net.Pipe()
			go m.handleConn(c2)
			return c1, nil
		},
	})

	t.Cleanup(func() {
		m.mu.Lock()
		m.closed = true
		m.mu.Unlock()
		_ = client.Close()
	})

	return m, client
}

func (m *miniRedis) handleConn(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	w := bufio.NewWriter(conn)

	for {
		args, err := readRESPArray(r)
		if err != nil {
			return
		}
		if len(args) == 0 {
			continue
		}

		cmd := strings.ToUpper(args[0])
		switch cmd {
		case "PING":
			_, _ = w.WriteString("+PONG\r\n")
		case "HELLO":
			_, _ = w.WriteString("-ERR unknown command 'HELLO'\r\n")
		case "CLIENT":
			_, _ = w.WriteString("+OK\r\n")
		case "GET":
			if len(args) < 2 {
				_, _ = w.WriteString("-ERR wrong number of arguments\r\n")
				break
			}
			val, ok := m.get(args[1])
			if !ok {
				_, _ = w.WriteString("$-1\r\n")
			} else {
				_, _ = fmt.Fprintf(w, "$%d\r\n%s\r\n", len(val), val)
			}
		case "SET":
			if len(args) < 3 {
				_, _ = w.WriteString("-ERR wrong number of arguments\r\n")
				break
			}
			var ttl time.Duration
			for i := 3; i < len(args); i++ {
				opt := strings.ToUpper(args[i])
				if opt == "PX" && i+1 < len(args) {
					ms, _ := strconv.ParseInt(args[i+1], 10, 64)
					ttl = time.Duration(ms) * time.Millisecond
					i++
				} else if opt == "EX" && i+1 < len(args) {
					sec, _ := strconv.ParseInt(args[i+1], 10, 64)
					ttl = time.Duration(sec) * time.Second
					i++
				}
			}
			m.set(args[1], args[2], ttl)
			_, _ = w.WriteString("+OK\r\n")
		case "DEL":
			deleted := m.del(args[1:]...)
			_, _ = fmt.Fprintf(w, ":%d\r\n", deleted)
		case "SCAN":
			pattern := "*"
			for i := 2; i < len(args); i++ {
				if strings.ToUpper(args[i]) == "MATCH" && i+1 < len(args) {
					pattern = args[i+1]
					i++
				}
			}
			keys := m.scan(pattern)
			_, _ = fmt.Fprintf(w, "*2\r\n$1\r\n0\r\n*%d\r\n", len(keys))
			for _, k := range keys {
				_, _ = fmt.Fprintf(w, "$%d\r\n%s\r\n", len(k), k)
			}
		default:
			_, _ = fmt.Fprintf(w, "-ERR unsupported command '%s'\r\n", cmd)
		}
		_ = w.Flush()
	}
}

func readRESPArray(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if len(line) == 0 || line[0] != '*' {
		return nil, errors.New("expected array")
	}
	n, err := strconv.Atoi(line[1:])
	if err != nil {
		return nil, err
	}
	args := make([]string, 0, n)
	for i := 0; i < n; i++ {
		hdr, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		hdr = strings.TrimSuffix(strings.TrimSuffix(hdr, "\n"), "\r")
		if len(hdr) == 0 || hdr[0] != '$' {
			return nil, errors.New("expected bulk string")
		}
		sz, err := strconv.Atoi(hdr[1:])
		if err != nil {
			return nil, err
		}
		buf := make([]byte, sz+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		args = append(args, string(buf[:sz]))
	}
	return args, nil
}

func (m *miniRedis) get(key string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.data[key]
	if !ok {
		return "", false
	}
	if !entry.exp.IsZero() && time.Now().After(entry.exp) {
		delete(m.data, key)
		return "", false
	}
	return entry.val, true
}

func (m *miniRedis) getEntry(key string) (miniRedisEntry, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.data[key]
	return entry, ok
}

func (m *miniRedis) set(key, val string, ttl time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var exp time.Time
	if ttl > 0 {
		exp = time.Now().Add(ttl)
	}
	m.data[key] = miniRedisEntry{val: val, exp: exp}
}

func (m *miniRedis) del(keys ...string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for _, k := range keys {
		if _, ok := m.data[k]; ok {
			delete(m.data, k)
			count++
		}
	}
	return count
}

func (m *miniRedis) scan(pattern string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var keys []string
	for k, entry := range m.data {
		if !entry.exp.IsZero() && time.Now().After(entry.exp) {
			delete(m.data, k)
			continue
		}
		if matched, _ := filepath.Match(pattern, k); matched {
			keys = append(keys, k)
		}
	}
	return keys
}

// mockDialector lets GORM execute repository methods in-memory without CGO/SQLite.
type mockDialector struct {
	onQuery  func(*gorm.DB)
	onCreate func(*gorm.DB)
	onUpdate func(*gorm.DB)
	onDelete func(*gorm.DB)
}

func (d *mockDialector) Name() string { return "mock" }

func (d *mockDialector) Initialize(db *gorm.DB) error {
	_ = db.Callback().Query().Replace("gorm:query", func(tx *gorm.DB) {
		if d.onQuery != nil {
			d.onQuery(tx)
		}
	})
	_ = db.Callback().Create().Replace("gorm:create", func(tx *gorm.DB) {
		if d.onCreate != nil {
			d.onCreate(tx)
		}
	})
	_ = db.Callback().Update().Replace("gorm:update", func(tx *gorm.DB) {
		if d.onUpdate != nil {
			d.onUpdate(tx)
		}
	})
	_ = db.Callback().Delete().Replace("gorm:delete", func(tx *gorm.DB) {
		if d.onDelete != nil {
			d.onDelete(tx)
		}
	})
	return nil
}

func (d *mockDialector) Migrator(db *gorm.DB) gorm.Migrator    { return nil }
func (d *mockDialector) DataTypeOf(field *schema.Field) string { return "text" }
func (d *mockDialector) DefaultValueOf(field *schema.Field) clause.Expression {
	return clause.Expr{SQL: "NULL"}
}
func (d *mockDialector) BindVarTo(writer clause.Writer, stmt *gorm.Statement, v interface{}) {
	_ = writer.WriteByte('?')
}
func (d *mockDialector) QuoteTo(writer clause.Writer, str string) {
	_, _ = writer.WriteString(str)
}
func (d *mockDialector) Explain(sql string, vars ...interface{}) string { return sql }

func openMockDB(t *testing.T, d *mockDialector) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(d, &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open mock gorm DB: %v", err)
	}
	return db
}

func TestAuthRepository_RedisCacheHitMissAndPasswordPreserved(t *testing.T) {
	mr, client := startMiniRedis(t)
	hashed := "$2a$10$hashedpasswordvalue"
	dbCalls := 0

	db := openMockDB(t, &mockDialector{
		onQuery: func(tx *gorm.DB) {
			dbCalls++
			dest := tx.Statement.Dest.(*entities.UserEntity)
			*dest = entities.UserEntity{
				ID:       42,
				Name:     "Alice",
				Email:    "alice@example.com",
				Password: &hashed,
			}
		},
		onCreate: func(tx *gorm.DB) {
			user := tx.Statement.Dest.(*entities.UserEntity)
			user.ID = 43
		},
	})

	repo := NewAuthRepositoryImpl(db, client)

	// First call: Cache Miss -> hits DB -> stores in Redis with ~10m TTL.
	u1, err := repo.FindByEmail("Alice@Example.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dbCalls != 1 {
		t.Fatalf("expected 1 DB call on cache miss, got %d", dbCalls)
	}
	if u1.Password == nil || *u1.Password != hashed {
		t.Fatalf("expected password hash preserved on miss, got %v", u1.Password)
	}

	entry, ok := mr.getEntry("auth:user:email:alice@example.com")
	if !ok {
		t.Fatal("expected user cached in Redis")
	}
	remaining := time.Until(entry.exp)
	if remaining < 9*time.Minute || remaining > 10*time.Minute+5*time.Second {
		t.Fatalf("expected ~10m TTL, got %v", remaining)
	}

	// Second call: Cache Hit -> no DB call, password hash still preserved!
	u2, err := repo.FindByEmail("alice@example.com")
	if err != nil {
		t.Fatalf("unexpected error on cache hit: %v", err)
	}
	if dbCalls != 1 {
		t.Fatalf("expected DB not called on cache hit, got %d calls", dbCalls)
	}
	if u2.Password == nil || *u2.Password != hashed {
		t.Fatalf("expected password hash preserved on cache hit, got %v", u2.Password)
	}

	// CreateUser should invalidate email cache.
	if err := repo.CreateUser(&entities.UserEntity{Name: "Alice", Email: "alice@example.com"}); err != nil {
		t.Fatalf("unexpected create error: %v", err)
	}
	if _, ok := mr.get("auth:user:email:alice@example.com"); ok {
		t.Fatal("expected email cache invalidated after CreateUser")
	}
}

func TestMoodInsightOverview_CacheAndCrossRepoInvalidation(t *testing.T) {
	mr, client := startMiniRedis(t)
	moodDBCalls := 0
	insightDBCalls := 0
	overviewDBCalls := 0

	sampleLogs := []entities.MoodLogEntity{
		{ID: 1, UserID: 5, Mood: 4, Causes: "work"},
	}

	moodDB := journalTestDB(t)
	sampleLogs[0].CreatedAt = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	if err := moodDB.Create(&sampleLogs[0]).Error; err != nil {
		t.Fatal(err)
	}
	moodDB.Callback().Query().After("gorm:query").Register("count_reads", func(_ *gorm.DB) { moodDBCalls++ })
	insightDB := openMockDB(t, &mockDialector{
		onQuery: func(tx *gorm.DB) {
			insightDBCalls++
			dest := tx.Statement.Dest.(*[]entities.MoodLogEntity)
			*dest = sampleLogs
		},
	})
	overviewDB := openMockDB(t, &mockDialector{
		onQuery: func(tx *gorm.DB) {
			overviewDBCalls++
			dest := tx.Statement.Dest.(*[]entities.MoodLogEntity)
			*dest = sampleLogs
		},
	})

	moodRepo := NewMoodLogsRepository(moodDB, client)
	insightRepo := NewInsightRepositoryImpl(insightDB, client)
	overviewRepo := NewOverviewRepositoryImpl(overviewDB, client)

	day := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)

	// Populate caches via Miss -> DB -> Set.
	if logs, err := moodRepo.FindMoodLogsByDate(5, day); err != nil || len(logs) != 1 {
		t.Fatalf("unexpected mood logs result: %v, err=%v", logs, err)
	}
	if logs, err := insightRepo.FindInsightLogs(5, nil); err != nil || len(logs) != 1 {
		t.Fatalf("unexpected insight(all) result: %v, err=%v", logs, err)
	}
	if logs, err := insightRepo.FindInsightLogs(5, &day); err != nil || len(logs) != 1 {
		t.Fatalf("unexpected insight(date) result: %v, err=%v", logs, err)
	}
	if logs, err := overviewRepo.FindMoodLogsByDateRange(5, start, end); err != nil || len(logs) != 1 {
		t.Fatalf("unexpected overview result: %v, err=%v", logs, err)
	}

	// Second reads must all be Cache Hits.
	_, _ = moodRepo.FindMoodLogsByDate(5, day)
	_, _ = insightRepo.FindInsightLogs(5, nil)
	_, _ = insightRepo.FindInsightLogs(5, &day)
	_, _ = overviewRepo.FindMoodLogsByDateRange(5, start, end)

	if moodDBCalls != 1 || insightDBCalls != 2 || overviewDBCalls != 1 {
		t.Fatalf("expected cache hits on second calls, got mood=%d insight=%d overview=%d",
			moodDBCalls, insightDBCalls, overviewDBCalls)
	}

	// Writing a mood log for user 5 must invalidate mood_logs, insights, and overview caches for user 5.
	if err := moodRepo.CreateMoodLog(&entities.MoodLogEntity{UserID: 5, Mood: 5, Causes: "sleep"}); err != nil {
		t.Fatalf("unexpected create mood log error: %v", err)
	}

	for _, key := range []string{
		"mood_logs:user:5:date:2026-12-30",
		"insights:user:5:all",
		"insights:user:5:date:2026-12-30",
		"overview:user:5:range:2026-12-01:2026-12-31",
	} {
		if _, ok := mr.get(key); ok {
			t.Fatalf("expected key %s to be invalidated after CreateMoodLog", key)
		}
	}

	// Re-populate and test UpdateMoodLog & DeleteMoodLog invalidation.
	_, _ = moodRepo.FindMoodLogsByDate(5, day)
	_, _ = overviewRepo.FindMoodLogsByDateRange(5, start, end)
	if err := moodRepo.UpdateMoodLog(&entities.MoodLogEntity{ID: 1, UserID: 5, Mood: 3, Causes: "work"}, true); err != nil {
		t.Fatalf("unexpected update error: %v", err)
	}
	if _, ok := mr.get("mood_logs:user:5:date:2026-12-30"); ok {
		t.Fatal("expected mood_logs cache invalidated after UpdateMoodLog")
	}
	if _, ok := mr.get("overview:user:5:range:2026-12-01:2026-12-31"); ok {
		t.Fatal("expected overview cache invalidated after UpdateMoodLog")
	}

	_, _ = insightRepo.FindInsightLogs(5, nil)
	if err := moodRepo.DeleteMoodLog(1, 5); err != nil {
		t.Fatalf("unexpected delete error: %v", err)
	}
	if _, ok := mr.get("insights:user:5:all"); ok {
		t.Fatal("expected insights cache invalidated after DeleteMoodLog")
	}
}

func TestCustomCauseRepository_CacheHitMissAndInvalidation(t *testing.T) {
	mr, client := startMiniRedis(t)
	dbCalls := 0

	db := journalTestDB(t)
	if err := db.Create(&entities.CustomCauseEntity{UserID: 3, Name: "Exercise"}).Error; err != nil {
		t.Fatal(err)
	}
	db.Callback().Query().After("gorm:query").Register("count_reads", func(_ *gorm.DB) { dbCalls++ })
	repo := NewCustomCauseRepositoryImpl(db, client)

	// Cache Miss -> DB -> Cache Set
	causes, err := repo.FindByUserID(3)
	if err != nil || len(*causes) != 1 {
		t.Fatalf("expected 1 cause, got %+v, err=%v", causes, err)
	}
	if dbCalls != 1 {
		t.Fatalf("expected 1 DB call, got %d", dbCalls)
	}
	entry, ok := mr.getEntry("custom_causes:user:3")
	if !ok {
		t.Fatal("expected custom_causes cached in Redis")
	}
	if remaining := time.Until(entry.exp); remaining < 9*time.Minute || remaining > 10*time.Minute+5*time.Second {
		t.Fatalf("expected ~10m TTL, got %v", remaining)
	}

	// Cache Hit -> no DB call
	_, _ = repo.FindByUserID(3)
	if dbCalls != 1 {
		t.Fatalf("expected cache hit without DB call, got %d", dbCalls)
	}

	// Create, Update, Delete should clear cache
	if err := repo.Create(&entities.CustomCauseEntity{UserID: 3, Name: "Music"}); err != nil {
		t.Fatalf("unexpected create error: %v", err)
	}
	if _, ok := mr.get("custom_causes:user:3"); ok {
		t.Fatal("expected cache cleared after Create")
	}

	_, _ = repo.FindByUserID(3)
	if err := repo.Update(&entities.CustomCauseEntity{ID: 1, UserID: 3, Name: "Reading"}); err != nil {
		t.Fatalf("unexpected update error: %v", err)
	}
	if _, ok := mr.get("custom_causes:user:3"); ok {
		t.Fatal("expected cache cleared after Update")
	}

	_, _ = repo.FindByUserID(3)
	if err := repo.Delete(1, 3); err != nil {
		t.Fatalf("unexpected delete error: %v", err)
	}
	if _, ok := mr.get("custom_causes:user:3"); ok {
		t.Fatal("expected cache cleared after Delete")
	}
}

func TestCustomCauseRepository_NilRedisFallback(t *testing.T) {
	dbCalls := 0
	db := openMockDB(t, &mockDialector{
		onQuery: func(tx *gorm.DB) {
			dbCalls++
			dest := tx.Statement.Dest.(*[]entities.CustomCauseEntity)
			*dest = []entities.CustomCauseEntity{{ID: 1, UserID: 3, Name: "Exercise"}}
		},
		onCreate: func(tx *gorm.DB) {
			cause := tx.Statement.Dest.(*entities.CustomCauseEntity)
			cause.ID = 2
		},
	})

	repo := NewCustomCauseRepositoryImpl(db, nil)

	causes, err := repo.FindByUserID(3)
	if err != nil || len(*causes) != 1 {
		t.Fatalf("expected fallback to DB when redis is nil, got %+v, err=%v", causes, err)
	}
	_, _ = repo.FindByUserID(3)
	if dbCalls != 2 {
		t.Fatalf("expected 2 DB calls with nil redis, got %d", dbCalls)
	}
	if err := repo.Create(&entities.CustomCauseEntity{UserID: 3, Name: "Music"}); err != nil {
		t.Fatalf("unexpected create error with nil redis: %v", err)
	}
}

func journalTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { conn.Close() })
	if err := db.AutoMigrate(&entities.CustomCauseEntity{}, &entities.MoodLogEntity{}, &entities.StreakEntity{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestJournalRollback(t *testing.T) {
	db := journalTestDB(t)
	causes := NewCustomCauseRepositoryImpl(db, nil)
	logs := NewMoodLogsRepository(db, nil)
	cause := entities.CustomCauseEntity{UserID: 1, Name: "study"}
	if err := causes.Create(&cause); err != nil {
		t.Fatal(err)
	}
	if err := logs.CreateMoodLog(&entities.MoodLogEntity{UserID: 1, Mood: 4, Causes: "study"}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TRIGGER reject_update BEFORE UPDATE ON mood_log_entities BEGIN SELECT RAISE(ABORT,'test failure'); END").Error; err != nil {
		t.Fatal(err)
	}
	cause.Name = "changed"
	if err := causes.Update(&cause); err == nil {
		t.Fatal("expected transaction failure")
	}
	var original entities.CustomCauseEntity
	if err := db.First(&original, cause.ID).Error; err != nil || original.Name != "study" {
		t.Fatal(original, err)
	}
	if err := db.Exec("CREATE TRIGGER reject_streak BEFORE INSERT ON streak_entities BEGIN SELECT RAISE(ABORT,'test failure'); END").Error; err != nil {
		t.Fatal(err)
	}
	if err := logs.CreateMoodLog(&entities.MoodLogEntity{UserID: 2, Mood: 4, Causes: "study"}); err == nil {
		t.Fatal("expected transaction failure")
	}
	var count int64
	if err := db.Model(&entities.MoodLogEntity{}).Where("user_id = ?", 2).Count(&count).Error; err != nil || count != 0 {
		t.Fatal(count, err)
	}
}
