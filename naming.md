# Names that mislead

Developers and agents read code by its names. This file catalogs names that made a reader stop, for a later effort on
naming. Add a name when a review finds one. No tool reads this file.

| Name                    | Where                                          | What misleads                                                                                             | Suggestion                        |
|-------------------------|------------------------------------------------|-----------------------------------------------------------------------------------------------------------|-----------------------------------|
| `Closes`, `ClosesQuery` | odh `modules/menu/internal/model/stock.go:144` | Reads as a verb, or as "closures". It holds the query for the time the restaurant closes.                 | `ClosingTime`, `ClosingTimeQuery` |
| `whole`                 | odh `mcp/cart.go:267`                          | An adjective. At the call site, `whole(err)` asks nothing. It reports whether err refuses the whole cart. | `refusesWholeCart`                |

## Patterns

- A name that reads as another part of speech, as `Closes` reads as a verb.
- A bool func named by an adjective. Name it by the question its call site asks, as `if refusesWholeCart(err)`.
- A riddle in a comment often sits on a muddy name: the comment works around the name. The comment on `PauseCmd`
  stuttered over `Closes`.
