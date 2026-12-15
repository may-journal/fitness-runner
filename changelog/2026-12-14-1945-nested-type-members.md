### 2026.12.14.1945

> Two nested types with one name, in different outer types, keep their own members in the code view.

- Fix: the code view keys each member by its full owner, as `Shop.Item.price`, so same-named nested types no longer collide.
- Fix: in Java and TypeScript, `Item.price` reaches the member inside the type that uses it, else a top-level `Item.price`.
- Fix: Swift relates a short name only when one declaration ends with it, never to the wrong type.
- Test: 0014.1 runs a repo's own Go check over two Java types that each hold a nested `Item`, and a top-level one.
