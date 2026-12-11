package agentmanager

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/library/diagnostics"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func profileIdentity(tenantID string, agentRecordID int64) agentmodel.Identity {
	return agentmodel.Identity{TenantId: tenantID, AgentRecordId: agentRecordID, AgentId: "agent-a", AgentType: agentmodel.AgentTypeTask}
}

// heapBundle 是只含堆内存剖析的 zip，与 Agent 传回的格式相同。
func heapBundle(t *testing.T) []byte {
	t.Helper()
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	entry, err := archive.Create(diagnostics.ProfileHeap.EntryName())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("heap-profile")); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestProfileCommandsCarryEverySelectedType(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires the Redis integration service")
	}
	ctx := context.Background()
	request := diagnostics.Request{
		TenantID: "acme", TargetType: diagnostics.TargetAgent, TargetID: "79", ID: strconv.FormatInt(snowflake.GenID(), 10),
		ProfileTypes: []diagnostics.ProfileType{diagnostics.ProfileCPU, diagnostics.ProfileGoroutine}, Seconds: 15,
		Deadline: time.Now().Add(time.Minute),
	}
	if err := diagnostics.Enqueue(ctx, request); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = diagnostics.Withdraw(ctx, request) })
	// 网关缓存最多 2 秒：第一次没读到刚登记的请求时，等缓存过期再读一次。
	commands := profileCommands(ctx, profileIdentity("acme", 79))
	if len(commands) == 0 {
		time.Sleep(2100 * time.Millisecond)
		commands = profileCommands(ctx, profileIdentity("acme", 79))
	}
	if len(commands) != 1 {
		t.Fatalf("commands = %+v, want the one request for agent 79", commands)
	}
	command, ok := commands[0].Payload.(agentmodel.TaskCommand)
	if !ok || command.Type != "profile" || command.Seconds != 15 || len(command.ProfileTypes) != 2 ||
		command.ProfileTypes[0] != "cpu" || command.ProfileTypes[1] != "goroutine" {
		t.Fatalf("command = %+v, want cpu and goroutine for 15 seconds", commands[0].Payload)
	}
}

func errorKey(err error) string {
	return gerror.Code(err).Message()
}
