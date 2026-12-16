#!/usr/bin/env python3
"""A tiny MCP server (stdio, JSON-RPC) for the pluck real-harness checklist.

It offers one tool, pluck_echo, which returns its text with a greeting taken
from the PLUCK_GREETING environment variable, so the checklist can see that
the harness started the server and filled in its env placeholder.
"""
import json
import os
import sys

TOOL = {
    "name": "pluck_echo",
    "description": "Echo text back, with the pluck checklist greeting",
    "inputSchema": {"type": "object", "properties": {"text": {"type": "string"}}, "required": ["text"]},
}


def send(message):
    sys.stdout.write(json.dumps(message) + "\n")
    sys.stdout.flush()


def reply(msg_id, result):
    send({"jsonrpc": "2.0", "id": msg_id, "result": result})


def error(msg_id, code, message):
    send({"jsonrpc": "2.0", "id": msg_id, "error": {"code": code, "message": message}})


def handle(msg):
    method, msg_id = msg.get("method"), msg.get("id")
    if msg_id is None:
        return  # a notification
    params = msg.get("params") or {}
    if method == "initialize":
        reply(msg_id, {
            "protocolVersion": params.get("protocolVersion", "2025-06-18"),
            "capabilities": {"tools": {}},
            "serverInfo": {"name": "pluck-echo", "version": "1.0.0"},
        })
    elif method == "tools/list":
        reply(msg_id, {"tools": [TOOL]})
    elif method == "tools/call":
        text = (params.get("arguments") or {}).get("text", "")
        greeting = os.environ.get("PLUCK_GREETING", "(unset)")
        reply(msg_id, {"content": [{"type": "text", "text": f"PLUCK-ECHO: {text} (greeting: {greeting})"}]})
    else:
        error(msg_id, -32601, "method not found")


def main():
    for line in sys.stdin:
        line = line.strip()
        if not line:
            continue
        try:
            msg = json.loads(line)
        except json.JSONDecodeError:
            error(None, -32700, "parse error")
            continue
        handle(msg)


if __name__ == "__main__":
    main()
