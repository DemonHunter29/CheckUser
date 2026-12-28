package connection

import (
	"context"
	"log"
	"regexp"

	"github.com/DemonHunter29/CheckUser/src/data/conta"
	"github.com/DemonHunter29/CheckUser/src/domain/contract"
)

type sshConnection struct {
	executor contract.Executor
	next     contract.CountConnection
}

func NewSSHConnection(executor contract.Executor) contract.CountConnection {
	return &sshConnection{executor: executor}
}

func (ssh *sshConnection) SetNext(connection contract.CountConnection) {
	ssh.next = connection
}

func (s *sshConnection) ByUsername(ctx context.Context, username string) (int, error) {
	totalConnections := 0
	if c, ok := conta.BuscarCliente(username); ok {
		// NÃO propaga erro de `ps`: exit 1 é normal quando o usuário não tem
		// processos (nenhum sshd spawned). Antes esse erro abortava o chain
		// inteiro e impedia os counters DTProto/HCP de serem chamados.
		result, _ := s.executor.Execute(ctx, "ps", "-u", c.UIDTexto())
		totalConnections = len(sshdNoPs.FindAllString(result, -1))
		log.Printf("[ssh] ps -u %d (%s): %d sshd process(es)", c.UID, username, totalConnections)
	}
	if s.next != nil {
		count, err := s.next.ByUsername(ctx, username)
		if err == nil {
			totalConnections += count
		}
	}

	return totalConnections, nil
}

var sshdNoPs = regexp.MustCompile(`.*sshd`)

// Kill só vale para conta de cliente que está no passwd.
func (s *sshConnection) Kill(ctx context.Context, username string) {
	c, ok := conta.BuscarCliente(username)
	if !ok {
		log.Printf("[ssh] kill: %q não é conta de cliente, nada a fazer", username)
		return
	}
	if _, err := s.executor.Execute(ctx, "pkill", "-u", c.UIDTexto(), "sshd"); err != nil {
		log.Printf("[ssh] kill: pkill de %s: %v", username, err)
	}
	if s.next != nil {
		s.next.Kill(ctx, username)
	}
}

func (s *sshConnection) All(ctx context.Context) (int, error) {
	result, _ := s.executor.Execute(ctx, "ps", "-ef")
	// Tolera erro — se o ps falhar, segue com totalConnections=0 do SSH e
	// delega pro próximo counter (DTProto/HCP).

	sshdPattern := regexp.MustCompile(`(?m)^(\S+)\s+\d+\s+\d+\s+\d+\s+\d+:\d+\s+.*\bsshd\b.*$`)
	processMatches := sshdPattern.FindAllStringSubmatch(string(result), -1)
	forbiddenUsernames := map[string]bool{
		"root":   true,
		"nobody": true,
		"grep":   true,
	}

	totalConnections := 0
	for _, match := range processMatches {
		username := match[1]
		if !forbiddenUsernames[username] {
			totalConnections++
		}
	}

	if s.next != nil {
		count, err := s.next.All(ctx)
		if err == nil {
			totalConnections += count
		}
	}

	return totalConnections, nil
}
