package base

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path"
	"strings"
	"testing"

	"terax_server/config"
	"terax_server/pkg/jwt"
	rds "terax_server/pkg/redis"

	"github.com/redis/go-redis/v9"

	"terax_server/pkg/redisfixture"
)

type onlineRevocationFixture struct {
	values  map[string]string
	tokens  map[string]bool
	index   map[string]bool
	events  []map[string]interface{}
	failure error
}

func (f *onlineRevocationFixture) ProcessCommand(_ context.Context, cmd redis.Cmder) error {
	args := cmd.Args()
	cmd.SetErr(nil)
	switch args[0] {
	case "mget":
		values := make([]interface{}, 0, len(args)-1)
		for _, key := range args[1:] {
			if value, ok := f.values[key.(string)]; ok {
				values = append(values, value)
			} else {
				values = append(values, nil)
			}
		}
		cmd.(*redis.SliceCmd).SetVal(values)
	case "zrem":
		for _, member := range args[2:] {
			delete(f.index, member.(string))
		}
		cmd.(*redis.IntCmd).SetVal(1)
	case "zrangebyscore":
		members := []string{}
		for member := range f.index {
			members = append(members, member)
		}
		cmd.(*redis.StringSliceCmd).SetVal(members)
	case "eval":
		token := args[5].(string)
		delete(f.tokens, token)
		key := args[4].(string)
		if f.values[key] == token {
			delete(f.values, key)
		}
		cmd.(*redis.Cmd).SetVal(int64(1))
	case "get":
		value, ok := f.values[args[1].(string)]
		if !ok {
			cmd.SetErr(redis.Nil)
		} else {
			cmd.(*redis.StringCmd).SetVal(value)
		}
	case "srem":
		delete(f.tokens, args[2].(string))
		cmd.(*redis.IntCmd).SetVal(1)
	case "sismember":
		cmd.(*redis.BoolCmd).SetVal(f.tokens[args[2].(string)])
	case "sscan":
		values := []string{}
		for token := range f.tokens {
			values = append(values, token)
		}
		cmd.(*redis.ScanCmd).SetVal(values, 0)
	case "del":
		for _, arg := range args[1:] {
			key := arg.(string)
			delete(f.values, key)
			if key == AdminTokens(42) {
				clear(f.tokens)
			}
		}
		cmd.(*redis.IntCmd).SetVal(1)
	case "scan":
		keys := []string{}
		pattern := ""
		for i, arg := range args {
			if arg == "match" && i+1 < len(args) {
				pattern, _ = args[i+1].(string)
			}
		}
		for key := range f.values {
			if matched, _ := path.Match(pattern, key); matched {
				keys = append(keys, key)
			}
		}
		if matched, _ := path.Match(pattern, AdminTokens(42)); matched && len(f.tokens) > 0 {
			keys = append(keys, AdminTokens(42))
		}
		cmd.(*redis.ScanCmd).SetVal(keys, 0)
	case "publish":
		if f.failure != nil {
			cmd.SetErr(f.failure)
			return nil
		}
		if args[1] != AdminSessionKickChannel {
			return errors.New("unexpected revocation channel")
		}
		var event map[string]interface{}
		if err := json.Unmarshal(args[2].([]byte), &event); err != nil {
			return err
		}
		f.events = append(f.events, event)
		cmd.(*redis.IntCmd).SetVal(1)
	default:
		return errors.New("unexpected fixture command")
	}
	return nil
}
func (f *onlineRevocationFixture) ProcessCommands(ctx context.Context, commands []redis.Cmder) error {
	for _, command := range commands {
		if err := f.ProcessCommand(ctx, command); err != nil {
			return err
		}
	}
	return nil
}

func newOnlineRevocationFixture(t *testing.T) (*OnlineService, *onlineRevocationFixture) {
	t.Helper()
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1})
	hashA := apiAccessTokenHash("token-a")
	hashB := apiAccessTokenHash("token-b")
	digestA := AdminTokenDigest("token-a")
	digestB := AdminTokenDigest("token-b")
	fixture := &onlineRevocationFixture{values: map[string]string{
		AdminOnlineSession(42, "a"): `{"tokenHash":"` + hashA + `"}`,
		AdminOnlineSession(42, "b"): `{"tokenHash":"` + hashB + `"}`,
		AdminToken(42):              digestB,
		AdminOnlinePrefix + "42":    `{"tokenHash":"` + apiAccessTokenHash("legacy-token") + `"}`,
	}, tokens: map[string]bool{digestA: true, digestB: true}, index: map[string]bool{"42:a": true, "42:b": true}}
	client.AddHook(redisfixture.NewHook(fixture))
	previous := rds.Client
	rds.Client = client
	t.Cleanup(func() { rds.Client = previous; client.Close() })
	return NewOnlineService(client), fixture
}

func TestForceLogoutAuditUsesSafeTargetIdentity(t *testing.T) {
	service, fixture := newOnlineRevocationFixture(t)
	fixture.values[AdminName(42)] = "ops"
	detail := service.logoutAuditTarget(context.Background(), AdminOnlineSession(42, "a"))
	if detail["scope"] != "session" || detail["targetSessionId"] != "a" || detail["targetUserName"] != "ops" || len(detail["targetTokenHash"].(string)) != 64 {
		t.Fatalf("target identity missing: %+v", detail)
	}
	raw, err := json.Marshal(detail)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "token-a") || strings.Contains(string(raw), "jwtToken") {
		t.Fatalf("audit exposed bearer: %s", raw)
	}
	all := service.logoutAuditTarget(context.Background(), "42")
	if all["scope"] != "all" || all["targetSessionId"] != "" || all["targetUserName"] != "ops" {
		t.Fatalf("all-session target changed: %+v", all)
	}
	fixture.values[AdminOnlineSession(42, "a")] = "invalid-json"
	unknown := service.logoutAuditTarget(context.Background(), AdminOnlineSession(42, "a"))
	if unknown["snapshotState"] != "unknown" || unknown["sessionRecordState"] != "unknown" || unknown["targetTokenHash"] != nil {
		t.Fatalf("failed session read appeared known: %+v", unknown)
	}
}

func TestSecurityForceLogoutTargetsOneSession(t *testing.T) {
	for _, mode := range []string{"multi", "single"} {
		t.Run(mode, func(t *testing.T) {
			service, fixture := newOnlineRevocationFixture(t)
			digestA := AdminTokenDigest("token-a")
			digestB := AdminTokenDigest("token-b")
			if mode == "single" {
				fixture.values[AdminToken(42)] = digestA
			}
			if err := service.ForceLogout(AdminOnlineSession(42, "a")); err != nil {
				t.Fatal(err)
			}
			if len(fixture.events) != 1 {
				t.Fatalf("missing revocation: %v", fixture.events)
			}
			hash := sha256.Sum256([]byte("token-a"))
			event := fixture.events[0]
			if event["tokenHash"] != hex.EncodeToString(hash[:]) || event["userId"] != float64(42) || event["reason"] != "force_logout" {
				t.Fatalf("incorrect revocation: %v", event)
			}
			if fixture.tokens[digestA] || fixture.values[AdminOnlineSession(42, "a")] != "" {
				t.Fatal("target session not removed")
			}
			if !fixture.tokens[digestB] || fixture.values[AdminOnlineSession(42, "b")] == "" {
				t.Fatal("other session was removed")
			}
			if mode == "multi" && fixture.values[AdminToken(42)] != digestB {
				t.Fatal("different single-session token was removed")
			}
			if mode == "single" && fixture.values[AdminToken(42)] != "" {
				t.Fatal("matching single-session token survived")
			}
		})
	}
}

func TestSecurityForceLogoutAllLegacyEntryForms(t *testing.T) {
	for _, key := range []string{"42", AdminToken(42), AdminOnlinePrefix + "42"} {
		t.Run(key, func(t *testing.T) {
			service, fixture := newOnlineRevocationFixture(t)
			if err := service.ForceLogout(key); err != nil {
				t.Fatal(err)
			}
			if len(fixture.events) != 1 || fixture.events[0]["tokenHash"] != nil || fixture.events[0]["userId"] != float64(42) {
				t.Fatalf("missing user-wide revocation: %v", fixture.events)
			}
			if len(fixture.values) != 0 || len(fixture.tokens) != 0 {
				t.Fatalf("sessions survived: %v %v", fixture.values, fixture.tokens)
			}
		})
	}
}

func TestSecurityForceLogoutFailureRetainsRetryMetadata(t *testing.T) {
	service, fixture := newOnlineRevocationFixture(t)
	fixture.failure = errors.New("fixture publish failed")
	key := AdminOnlineSession(42, "a")
	if err := service.ForceLogout(key); !errors.Is(err, fixture.failure) {
		t.Fatalf("failure hidden: %v", err)
	}
	if fixture.values[key] == "" {
		t.Fatal("retry metadata removed before broadcast")
	}
	fixture.failure = nil
	if err := service.ForceLogout(key); err != nil {
		t.Fatal(err)
	}
	if len(fixture.events) != 1 || fixture.values[key] != "" {
		t.Fatalf("retry failed: %v %v", fixture.events, fixture.values)
	}
}

func TestSecurityForceLogoutMissingSessionDoesNotKickOtherSessions(t *testing.T) {
	service, fixture := newOnlineRevocationFixture(t)
	if err := service.ForceLogout(AdminOnlineSession(42, "missing")); err != nil {
		t.Fatal(err)
	}
	if len(fixture.events) != 0 || !fixture.tokens[AdminTokenDigest("token-b")] {
		t.Fatal("missing session caused a broad revocation")
	}
}

func TestSecurityOnlineFindsAndRevokesCredentialsWithoutDisplayRecords(t *testing.T) {
	service, fixture := newOnlineRevocationFixture(t)
	priorPeriod := config.C.App.TokenPeriod
	config.C.App.TokenPeriod = 60
	jwt.Init("fixture-online-secret")
	t.Cleanup(func() {
		config.C.App.TokenPeriod = priorPeriod
		if config.C.App.JwtSecret != "" {
			jwt.Init(config.C.App.JwtSecret)
		}
	})
	tokenA, _ := jwt.GenerateToken(42, 1, "missing-record")
	tokenB, _ := jwt.GenerateToken(42, 1, "other")
	fixture.values = map[string]string{AdminVersion(42): "1", AdminName(42): "admin"}
	fixture.tokens = map[string]bool{AdminTokenDigest(tokenA): true, AdminTokenDigest(tokenB): true}
	fixture.index = map[string]bool{"42:missing-record": true, "42:other": true}
	result, err := service.ListOnline("", "")
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 2 {
		t.Fatalf("registered credentials were hidden: %+v", result)
	}
	for _, row := range result.Rows {
		if row.RecordState != "missing" || row.CredentialState != "valid" {
			t.Fatalf("incorrect state: %+v", row)
		}
		if row.TokenHash == apiAccessTokenHash(tokenA) {
			if err := service.ForceLogout(row.TokenID); err != nil {
				t.Fatal(err)
			}
		}
	}
	if fixture.tokens[AdminTokenDigest(tokenA)] || !fixture.tokens[AdminTokenDigest(tokenB)] {
		t.Fatal("fingerprint revocation affected the wrong credential")
	}
	raw, _ := json.Marshal(result)
	if strings.Contains(string(raw), tokenA) || strings.Contains(string(raw), tokenB) {
		t.Fatal("online list exposed bearer tokens")
	}
}
