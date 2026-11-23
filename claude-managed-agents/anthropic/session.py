# /// script
# requires-python = ">=3.12"
# dependencies = ["anthropic==2.6.0"]
# ///
import json
import os
import sys
from pathlib import Path

from anthropic import Anthropic

LOCK = Path(__file__).with_name("claude-lock.json")
DEFAULT_PROMPT = "Run: uname -a; dmesg | head -3; curl -sS -m 5 https://example.com"


def main() -> int:
    ids = {r["kind"]: r["id"] for r in json.loads(LOCK.read_text())["resources"].values()}
    prompt = os.environ.get("CMA_PROMPT") or DEFAULT_PROMPT
    client = Anthropic()
    session = client.beta.sessions.create(agent=ids["agent"], environment_id=ids["environment"], title=os.environ.get("CMA_TITLE", "cma:session laptop"))
    print(f"session {session.id}", file=sys.stderr)
    # open the stream before sending, it only delivers events emitted after it opens
    with client.beta.sessions.events.stream(session.id) as stream:
        client.beta.sessions.events.send(
            session.id,
            events=[{"type": "user.message", "content": [{"type": "text", "text": prompt}]}],
        )
        for event in stream:
            match event.type:
                case "agent.tool_use":
                    print(f"[{event.name}] {event.input}", file=sys.stderr)
                case "agent.message":
                    for block in event.content:
                        if block.type == "text":
                            print(block.text)
                case "session.status_idle":
                    # idle with requires_action comes before the tool result, keep waiting
                    if getattr(event.stop_reason, "type", None) != "requires_action":
                        return 0
                case "session.error":
                    print(f"error: {event.error.message if event.error else 'unknown'}", file=sys.stderr)
                    return 1
    return 1


if __name__ == "__main__":
    sys.exit(main())
