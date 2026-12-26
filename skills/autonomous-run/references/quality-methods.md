# Choose techniques by the quality risk

Use the smallest technique that can answer the open question with credible evidence. Record the quality scenario, decision or test result where the project already keeps it.

| Trigger | Technique and useful evidence |
| --- | --- |
| The acceptable outcome is unclear | QAW or a short quality-attribute scenario. Capture stimulus, environment, response and a measurable acceptance threshold. |
| System structure must satisfy competing drivers | ADD. Link the selected responsibilities, interfaces and tactics to ranked quality scenarios. |
| An architectural choice puts quality attributes in tension | ATAM. Record sensitivity points, risks and evidence needed to exercise the scenario. |
| Two plausible investments have different costs and benefits | CBAM. Compare cost, utility and uncertainty over a stated period, including downstream maintenance. |
| Requirement and architecture assumptions constrain each other | Twin Peaks (Two Peaks). Iterate between a requirement, a design option and evidence from a spike. Keep the requirement and design rationale traceable. |
| State transitions or refinement must preserve consequential invariants | Event-B. Declare the abstract machine, guards and invariants. Record discharged and unresolved proof obligations when tooling is available. Link any refinement to implementation evidence. |
| Correctness must hold over a family of inputs or event sequences | Property-based tests. Capture the invariant and replay failures with a concrete counterexample or seed. |
| A user outcome crosses components or infrastructure | E2E tests. Run a representative outcome through production-like interfaces and record the observable result. |

A lightweight choice of tactics can be useful without claiming a formal workshop, evaluation or proof. Preserve the project's agreed evidence threshold. [SEI architectural methods](https://www.sei.cmu.edu/library/integrating-the-architecture-tradeoff-analysis-method-atam-with-the-cost-benefit-analysis-method-cbam/) · [Twin Peaks](https://www.cin.ufpe.br/~straw01/epapers/paper05/paper05.html) · [Event-B refinement](https://stups.hhu-hosting.de/handbook/rodin/current/html/tut_refinement.html)
