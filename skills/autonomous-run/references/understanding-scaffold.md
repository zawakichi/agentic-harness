# Human understanding scaffold

Start with the question the reader should be able to answer and render the smallest useful set of diagrams. Prefer the repository's existing notation. Mermaid in version-controlled Markdown is a portable default. Place persistent views near the source contracts or architecture docs and change-specific views in the PR/MR. A trivial change can link an existing view or explain briefly why the model is unaffected.

| Reader question | View |
| --- | --- |
| What are the project's concepts, responsibilities, and invariants? | DDD domain model. Use domain language and show the relationships affected by this change. |
| Which systems and people interact with the product? | C4 Context. Identify external actors, interactions and trust boundaries. |
| Where do responsibilities and data live? | C4 Container. Show independently running applications and data stores. Use a Component view inside a container when its internal responsibilities matter. |
| Which events change behavior or allow a next action? | State machine. Show guarded transitions, error states, and retry semantics. |
| Which teams or bounded contexts own each term and interface? | DDD Context Map. Name the direction of dependencies, contracts and boundaries where translation happens. |

Link each view to the authoritative file, API, contract or decision it depicts, and connect the changed behavior to a test or verification result. Label design proposals and uncertainties distinctly from behavior shown by the current implementation. Update the affected view when changing its source. Check that diagrams render, that names match the domain, and that missing services or states are not presented as implemented. [C4 diagram guide](https://c4model.com/diagrams)
