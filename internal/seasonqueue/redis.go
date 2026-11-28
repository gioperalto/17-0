// Package seasonqueue orders opaque, short-lived season work identifiers.
package seasonqueue

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var (
	ErrConfig = errors.New("invalid private Redis configuration")
	ErrFull   = errors.New("season queue full")
	ErrRedis  = errors.New("season queue Redis unavailable")
)

const Capacity = 32
const commandTimeout = 150 * time.Millisecond

type Store struct {
	addr, user, password, key string
	tls                       *tls.Config
}

func New(raw, namespace string, railway bool) (*Store, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "redis" && u.Scheme != "rediss") || (u.Path != "" && u.Path != "/" && u.Path != "/0") || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, ErrConfig
	}
	host := u.Hostname()
	if railway {
		label, ok := strings.CutSuffix(host, ".railway.internal")
		if !ok || label == "" || strings.Contains(label, ".") || strings.Trim(label, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-") != "" {
			return nil, ErrConfig
		}
	} else if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return nil, ErrConfig
	}
	port := u.Port()
	if port == "" {
		port = "6379"
	}
	if n, e := strconv.ParseUint(port, 10, 16); e != nil || n == 0 {
		return nil, ErrConfig
	}
	s := &Store{addr: net.JoinHostPort(host, port), key: "17-0:season:v1:" + namespace}
	if u.User != nil {
		s.user = u.User.Username()
		s.password, _ = u.User.Password()
		if s.password == "" {
			return nil, ErrConfig
		}
	}
	if u.Scheme == "rediss" {
		s.tls = &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	}
	return s, nil
}

// The whole queue is small and confined to one Redis hash. Redis TIME supplies
// wait and expiry clocks. An aged job goes ahead of non-aged jobs, oldest first.
// Rank, size and claim use exactly the same ordering under one atomic script.
const queueScript = `
local key, action, id = KEYS[1], ARGV[1], ARGV[2]
local t = redis.call('TIME')
local now = t[1] * 1000 + math.floor(t[2] / 1000)
local jobs, found = {}, false
local fields = redis.call('HGETALL', key)
for i = 1, #fields, 2 do
  local member = fields[i]
  if member ~= ':sequence' then
    local p,s,b = string.match(fields[i+1], '^(%d+):(%d+):(%d+)$')
    local born = tonumber(b)
    if born and now - born < 15000 then
      jobs[#jobs+1] = {member, tonumber(p), tonumber(s), born}
      if member == id then found = true end
    else
      redis.call('HDEL', key, member)
    end
  end
end
if action == 'enqueue' and not found then
  if #jobs >= tonumber(ARGV[4]) then return {-1,#jobs} end
  local seq = redis.call('HINCRBY', key, ':sequence', 1)
  redis.call('HSET', key, id, ARGV[3] .. ':' .. seq .. ':' .. string.format('%.0f',now))
  redis.call('PEXPIRE', key, 30000)
  jobs[#jobs+1] = {id, tonumber(ARGV[3]), seq, now}
end
table.sort(jobs,function(a,b)
  local agedA, agedB = now - a[4] >= 2000, now - b[4] >= 2000
  if agedA ~= agedB then return agedA end
  if not agedA and a[2] ~= b[2] then return a[2] > b[2] end
  return a[3] < b[3]
end)
if action == 'claim' then
  if #jobs == 0 then return '' end
  redis.call('HDEL', key, jobs[1][1])
  return jobs[1][1]
end
for i, job in ipairs(jobs) do
  if job[1] == id then return {i,#jobs} end
end
return {0,#jobs}
`

func (s *Store) Enqueue(ctx context.Context, id string, priority int) (int, int, error) {
	return s.position(ctx, "enqueue", id, priority)
}
func (s *Store) Rank(ctx context.Context, id string) (int, int, error) {
	return s.position(ctx, "rank", id, 0)
}
func (s *Store) position(ctx context.Context, action, id string, priority int) (int, int, error) {
	if id == "" || id == ":sequence" || priority < 0 || priority > 200000 {
		return 0, 0, ErrConfig
	}
	v, err := s.eval(ctx, action, id, priority)
	a, ok := v.([]any)
	if err != nil || !ok || len(a) != 2 {
		return 0, 0, ErrRedis
	}
	rank, ok1 := a[0].(int)
	total, ok2 := a[1].(int)
	if !ok1 || !ok2 || total < 0 || total > Capacity || rank > total || rank < -1 {
		return 0, 0, ErrRedis
	}
	if rank == -1 {
		return 0, 0, ErrFull
	}
	return rank, total, nil
}
func (s *Store) Claim(ctx context.Context) (string, error) {
	v, err := s.eval(ctx, "claim", "", 0)
	id, ok := v.(string)
	if err != nil || !ok {
		return "", ErrRedis
	}
	return id, nil
}

func (s *Store) eval(ctx context.Context, action, id string, priority int) (any, error) {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	dialer := net.Dialer{}
	var conn net.Conn
	var err error
	if s.tls == nil {
		conn, err = dialer.DialContext(ctx, "tcp", s.addr)
	} else {
		conn, err = (&tls.Dialer{NetDialer: &dialer, Config: s.tls}).DialContext(ctx, "tcp", s.addr)
	}
	if err != nil {
		return nil, ErrRedis
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if conn.SetDeadline(deadline) != nil {
		return nil, ErrRedis
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	r := bufio.NewReaderSize(conn, 1024)
	run := func(args ...string) (any, error) {
		var cmd strings.Builder
		fmt.Fprintf(&cmd, "*%d\r\n", len(args))
		for _, arg := range args {
			fmt.Fprintf(&cmd, "$%d\r\n%s\r\n", len(arg), arg)
		}
		if _, err := io.WriteString(conn, cmd.String()); err != nil {
			return nil, ErrRedis
		}
		return readReply(r, 0)
	}
	if s.password != "" {
		args := []string{"AUTH"}
		if s.user != "" {
			args = append(args, s.user)
		}
		v, err := run(append(args, s.password)...)
		if err != nil || v != "OK" {
			return nil, ErrRedis
		}
	}
	return run("EVAL", queueScript, "1", s.key, action, id, strconv.Itoa(priority), strconv.Itoa(Capacity))
}

func readReply(r *bufio.Reader, depth int) (any, error) {
	line, e := r.ReadSlice('\n')
	if e != nil || len(line) < 3 || line[len(line)-2] != '\r' {
		return nil, ErrRedis
	}
	body := string(line[1 : len(line)-2])
	switch line[0] {
	case '+':
		return body, nil
	case ':':
		n, err := strconv.Atoi(body)
		if err == nil {
			return n, nil
		}
	case '$':
		n, err := strconv.Atoi(body)
		if err == nil && n >= 0 && n <= 256 {
			p := make([]byte, n+2)
			if _, err := io.ReadFull(r, p); err == nil && string(p[n:]) == "\r\n" {
				return string(p[:n]), nil
			}
		}
	case '*':
		n, err := strconv.Atoi(body)
		if depth == 0 && err == nil && n == 2 {
			a := make([]any, n)
			for i := range a {
				a[i], err = readReply(r, depth+1)
				if err != nil {
					return nil, ErrRedis
				}
			}
			return a, nil
		}
	}
	return nil, ErrRedis
}
