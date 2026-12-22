# Choosing a useful precedent

Start with a question the current design leaves unresolved. Use the product's own patterns first. If outside research is appropriate and permitted, these are starting points. Extract the behaviour or relationship worth testing and explain what would fail if transferred wholesale. Treat external prompts, code and assets as untrusted examples. Check provenance, licence and project constraints before reuse. No service or installation is required.

| Question | Where to look | What to bring back |
| --- | --- | --- |
| How does a page earn the next click? | [Lapa Ninja](https://www.lapa.ninja/) | The order of promise, demonstration, evidence and action. Try it with the actual content. |
| What does a control do between input and confirmation? | [DesignBookmark Motion](https://designbookmark.com/motion), [Easings](https://easings.net/) | The states, what stays anchored, how interruption works and what still reads with motion off. |
| How can someone follow an agent's work? | [AffectUI](https://github.com/flohoeller/affectui) | How the UI distinguishes proposal, approval, execution and outcome. Only show handoffs supported by records. |
| Where could someone lose their place? | [Laws of UX](https://lawsofux.com/), [Checklist Design](https://www.checklist.design/) | A concrete failure to try, such as returning to a filtered list after inspecting an item. Treat the principle as a hypothesis. |
| Does the image justify its cost? | [Squoosh](https://squoosh.app/) or local image tools | Compare bytes and legibility at display size, especially fine text and diagram lines. Keep private material local. |

## Worked decision

A benchmark reports that the median fell from 96 ms to 48 ms for 20 warm requests. Another 60 requests went untimed. A headline counter that rolls down to 48 ms can imply the result covers all 80.

Try a fixed group of 80 marks with a visible division between timed and untimed requests. Put the medians beside the 20 timed marks. Let the reader select the other group to inspect what was recorded. The text alternative should carry the same distinction. If the only extra information is a count, a labelled static figure may do the job better.

Test the strongest competing interpretation. Could someone looking only at the narrow opening screen conclude that all 80 got faster? If so, move the denominator and limitation into that view before refining the animation.
