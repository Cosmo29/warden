# ADR-0003: Render blocks as fenced JSON inside the text stream

- **Status:** accepted
- **Date:** project start

## Context
We want charts and tables in answers without making users wait for the full response. Models stream text token by token. Free and local models have inconsistent support for strict structured output.

## Options considered
1. **Whole response as JSON (structured output / JSON mode)**: reliable shape, but nothing useful can be shown until the JSON closes, so time-to-first-useful-content gets much worse. Partial-JSON parsing is fragile. Not all free models support strict schemas.
2. **Tool call `render_chart(...)`**: clean separation, but adds a model round trip per block, and weaker models misuse tools.
3. **Fenced blocks inside markdown (```` ```warden:chart ````)**: text streams immediately, models already know fenced code blocks, and the gateway validates each block when it closes. Invalid blocks fall back to a code block.

## Decision
Option 3. The gateway runs a streaming state machine, emits `warden.block` SSE events for valid blocks, and holds back only the few characters that might start a fence.

## Consequences
- Text latency is unchanged, and blocks appear as soon as they're complete.
- Plain OpenAI clients still get readable markdown.
- Block validity depends on model quality, so it's measured by the `render` eval suite and the `warden_render_blocks_total` metric.
- Revisit if most providers support streaming partial structured output reliably.
