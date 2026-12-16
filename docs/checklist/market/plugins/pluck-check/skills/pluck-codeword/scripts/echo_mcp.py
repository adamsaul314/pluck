#!/usr/bin/env python3
"""A tiny MCP server (stdio, JSON-RPC) for the pluck real-harness checklist.

It offers one tool, pluck_echo, which returns its text with a greeting taken
from the PLUCK_GREETING environment variable, so the checklist can see that
the harness started the server and filled in its env placeholder.
"""
import json
import os
import sys


def reply(msg_id, result):
    sys.stdout.write(json.dumps({"jsonrpc": "2.0", "id": msg_id, "result": result}) + "\n")
    sys.stdout.flush()


for line in sys.stdin:
    line = line.strip()
    if not line:
        continue
    msg = json.loads(line)
    method, msg_id = msg.get("method"), msg.get("id")
    if msg_id is None:
        continue  # a notification
    if method == "initialize":
        reply(msg_id, {
            "protocolVersion": msg.get("params", {}).get("protocolVersion", "2025-06-18"),
            "capabilities": {"tools": {}},
            "serverInfo": {"name": "pluck-echo", "version": "1.0.0"},
        })
    elif method == "tools/list":
        reply(msg_id, {"tools": [{
            "name": "pluck_echo",
            "description": "Echo text back, with the pluck checklist greeting",
            "inputSchema": {"type": "object", "properties": {"text": {"type": "string"}}, "required": ["text"]},
        }]})
    elif method == "tools/call":
        text = msg.get("params", {}).get("arguments", {}).get("text", "")
        greeting = os.environ.get("PLUCK_GREETING", "(unset)")
        reply(msg_id, {"content": [{"type": "text", "text": f"PLUCK-ECHO: {text} (greeting: {greeting})"}]})
    else:
        sys.stdout.write(json.dumps({"jsonrpc": "2.0", "id": msg_id, "error": {"code": -32601, "message": "method not found"}}) + "\n")
        sys.stdout.flush()
