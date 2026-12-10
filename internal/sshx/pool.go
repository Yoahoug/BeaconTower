package sshx

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

const defaultIdleTTL = 5 * time.Minute

type poolSlot struct {
	mu       sync.Mutex
	serverID int64
	key      string
	conn     *Conn
	lastUsed time.Time
}

// Pool 持久化 SSH 连接池：同节点高频采集中仅通过已有加密传输层打开轻量执行通道，
// 消除反复 TCP 握手、KEX 密钥协商及目标机 auth.log/PAM 会话开销。
type Pool struct {
	mu      sync.Mutex
	slots   map[int64]*poolSlot
	idleTTL time.Duration
}

// NewPool 创建持久化 SSH 连接池。
func NewPool() *Pool {
	return &Pool{
		slots:   map[int64]*poolSlot{},
		idleTTL: defaultIdleTTL,
	}
}

func credSig(cred *Cred, storedFP string, strict bool) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%s:%d|%s|%s|%s|%s|%s|%s|%v",
		cred.Host, cred.Port, cred.Username, cred.AuthType,
		cred.Password, cred.PrivateKey, cred.Passphrase, storedFP, strict)
	return hex.EncodeToString(h.Sum(nil))
}

func (p *Pool) slotFor(serverID int64) *poolSlot {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.slots[serverID]
	if s == nil {
		s = &poolSlot{serverID: serverID}
		p.slots[serverID] = s
	}
	return s
}

// RunScript 复用（或按需重连）指定节点的持久化 SSH 会话执行只读脚本。
func (p *Pool) RunScript(ctx context.Context, serverID int64, cred *Cred, storedFP string, strict bool, script string) (*RunResult, error) {
	if cred == nil {
		return nil, errors.New("参数错误：SSH 凭据为空")
	}
	if p == nil || serverID <= 0 {
		return RunScript(ctx, cred, storedFP, strict, script)
	}
	sig := credSig(cred, storedFP, strict)
	slot := p.slotFor(serverID)

	conn, reused, err := slot.borrow(ctx, sig, cred, storedFP, strict)
	if err != nil {
		return nil, err
	}
	res, err := p.execOn(conn, ctx, script)
	if err != nil && reused && shouldReconnect(ctx, err) {
		// 仅当复用连接因断线/EOF/管道关闭失败时清槽并重拨一次
		slot.invalidate(conn)
		conn, _, dialErr := slot.borrow(ctx, sig, cred, storedFP, strict)
		if dialErr != nil {
			return nil, dialErr
		}
		return p.execOn(conn, ctx, script)
	}
	return res, err
}

func (p *Pool) execOn(conn *Conn, ctx context.Context, script string) (*RunResult, error) {
	out, err := conn.Run(ctx, script)
	if err != nil {
		return nil, err
	}
	return &RunResult{
		Out:       out,
		HostKeyFP: conn.HostKeyFP,
		LatencyMs: conn.LatencyMs,
	}, nil
}

func (s *poolSlot) borrow(ctx context.Context, sig string, cred *Cred, storedFP string, strict bool) (*Conn, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil && s.key == sig {
		s.lastUsed = time.Now()
		return s.conn, true, nil
	}
	if s.conn != nil {
		_ = s.conn.Close()
		s.conn = nil
	}
	conn, err := Dial(ctx, cred, storedFP, strict)
	if err != nil {
		return nil, false, err
	}
	s.key = sig
	s.conn = conn
	s.lastUsed = time.Now()
	return conn, false, nil
}

func (s *poolSlot) invalidate(bad *Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil && (bad == nil || s.conn == bad) {
		_ = s.conn.Close()
		s.conn = nil
	}
}

func shouldReconnect(ctx context.Context, err error) bool {
	if err == nil || ctx.Err() != nil {
		return false
	}
	var re *RemoteError
	if errors.As(err, &re) {
		return false // 远端命令正常执行并返回非零退出码，不是传输断线
	}
	msg := err.Error()
	if strings.Contains(msg, "认证失败") || strings.Contains(msg, "指纹不匹配") {
		return false
	}
	return true
}

// Evict 关闭并清除指定节点的复用连接（配置修改/删除/密钥轮换时调用）。
func (p *Pool) Evict(serverID int64) {
	if p == nil || serverID <= 0 {
		return
	}
	p.mu.Lock()
	slot := p.slots[serverID]
	delete(p.slots, serverID)
	p.mu.Unlock()
	if slot != nil {
		slot.invalidate(nil)
	}
}

// MaintainKeepalive 发送 SSH keepalive 心跳并回收长久未用的连接。
func (p *Pool) MaintainKeepalive() {
	if p == nil {
		return
	}
	p.mu.Lock()
	slots := make([]*poolSlot, 0, len(p.slots))
	for _, s := range p.slots {
		slots = append(slots, s)
	}
	p.mu.Unlock()

	now := time.Now()
	for _, s := range slots {
		s.mu.Lock()
		conn := s.conn
		idle := now.Sub(s.lastUsed) > p.idleTTL
		s.mu.Unlock()
		if conn == nil {
			continue
		}
		if idle {
			s.invalidate(conn)
			continue
		}
		if err := pingConn(conn, 4*time.Second); err != nil {
			s.invalidate(conn)
		}
	}
}

func pingConn(c *Conn, timeout time.Duration) error {
	if c == nil || c.client == nil {
		return errors.New("nil ssh client")
	}
	done := make(chan error, 1)
	go func() {
		_, _, err := c.client.SendRequest("keepalive@openssh.com", true, nil)
		done <- err
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-done:
		return err
	case <-timer.C:
		return errors.New("keepalive timeout")
	}
}

// CloseAll 关闭连接池内所有连接（退出收尾）。
func (p *Pool) CloseAll() {
	if p == nil {
		return
	}
	p.mu.Lock()
	slots := make([]*poolSlot, 0, len(p.slots))
	for id, s := range p.slots {
		slots = append(slots, s)
		delete(p.slots, id)
	}
	p.mu.Unlock()
	for _, s := range slots {
		s.invalidate(nil)
	}
}
