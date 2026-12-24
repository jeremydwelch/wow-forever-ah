package job

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeremydwelch/wow-forever-ah/internal/store"
	"github.com/jeremydwelch/wow-forever-ah/internal/store/storetest"
)

func TestRun(t *testing.T) {
	url := storetest.New(t).Config().ConnString()
	summary := []slog.Attr{slog.Int("done", 3)}
	boom := errors.New("boom")
	tests := []struct {
		name         string
		summary      []slog.Attr
		err, wantErr error
		logged       []string
		notLogged    string
	}{
		{"ok", summary, nil, nil, []string{`"msg":"run finished","done":3`}, "failed"},
		{"fails part way", summary, boom, boom, []string{`"msg":"run finished"`, `"msg":"test failed","err":"boom"`}, "skipped"},
		{"never starts", nil, boom, boom, []string{`"msg":"test failed"`}, "run finished"},
		{"another run holds the lock", nil, store.ErrLocked, nil, []string{`"msg":"skipped"`}, "failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", url)
			j := Job{Name: "test", MaxConns: 2, Work: func(ctx context.Context, pool *pgxpool.Pool, _ *slog.Logger) ([]slog.Attr, error) {
				if err := pool.Ping(ctx); err != nil {
					t.Errorf("no database: %v", err)
				}
				return tt.summary, tt.err
			}}
			var out strings.Builder
			if err := j.run(t.Context(), "no-such-file", &out); !errors.Is(err, tt.wantErr) {
				t.Errorf("got error %v, want %v", err, tt.wantErr)
			}
			for _, want := range tt.logged {
				if !strings.Contains(out.String(), want) {
					t.Errorf("log lacks %s:\n%s", want, out.String())
				}
			}
			if strings.Contains(out.String(), tt.notLogged) {
				t.Errorf("log has %q:\n%s", tt.notLogged, out.String())
			}
		})
	}
}

func TestRunNeedsDatabase(t *testing.T) {
	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte("DATABASE_URL=postgres://u:hunter2@127.0.0.1:1/x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	j := Job{Name: "test", Work: func(context.Context, *pgxpool.Pool, *slog.Logger) ([]slog.Attr, error) {
		t.Error("work ran without a database")
		return nil, nil
	}}

	t.Setenv("DATABASE_URL", "")
	var out strings.Builder
	if err := j.run(t.Context(), envFile, &out); err == nil || !strings.Contains(out.String(), "DATABASE_URL is not set") {
		t.Errorf("empty URL: got %v:\n%s", err, out.String())
	}

	if err := os.Unsetenv("DATABASE_URL"); err != nil { // so the file's value is used
		t.Fatal(err)
	}
	out.Reset()
	if err := j.run(t.Context(), envFile, &out); err == nil || strings.Contains(out.String(), "hunter2") {
		t.Errorf("unreachable: got %v (want an error without the password):\n%s", err, out.String())
	}
}
