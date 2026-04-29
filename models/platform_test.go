package models

import "testing"

func TestAgentTableName(t *testing.T) {
	if got := (Agent{}).TableName(); got != "agent_agents" {
		t.Errorf("Agent.TableName() = %q, want %q", got, "agent_agents")
	}
}

func TestAgentUserTableName(t *testing.T) {
	if got := (AgentUser{}).TableName(); got != "agent_users" {
		t.Errorf("AgentUser.TableName() = %q, want %q", got, "agent_users")
	}
}
