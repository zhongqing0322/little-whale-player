# Whale experimental MyGo residency fork

Original source: github.com/nya-owo/mygo at v0.7.1-0.20261209090558-c3b881bdda68, module github.com/egoist/mygo. The original MIT LICENSE and copyright notices are retained. No shared Go module cache or official Whale checkout is modified.

Local changes:
- ui/wallrestore.go and ui/bitmap.go: immutable album cover opt-in to at most two background JPEG/PNG restorations after ReleasePixels. A bounded 16 MiB cache of original-image small fallbacks and bounded 32 MiB completed-unuploaded RGBA cache. Main-thread generation/epoch checks prevent stale results after Update, hide, or dropped post callbacks; no worker fetches a URL. Normal bitmap API and software renderer unchanged.
- internal/scene/scene.go: optional TryPixels preserves synchronous Pixels; D3D11 hardware registration supports avoiding synchronous missing-mip generation on the hardware path only.
- internal/gpu/d3d11/d3d11.go + wall_cache.go: when opted-in cover texture missing, ask async restore, draw same-source fallback until full-quality texture arrives. Dedicated-VRAM queried via IDXGIAdapter.GetDesc; UMA/unknown/WARP retain original 32 MiB cap. Active wall cache adapts to up to three live cover working sets and <=3.125% dedicated VRAM, hard ceiling 256 MiB. Byte LRU always enforces cap except textures necessary to render the current frame (existing invariant). Do not discard retained wall textures solely by a 240-frame age while wall active. Idle returns unused textures; renderer Release drops all GPU resources. No diagnostics, test-host, audio or account changes.

The experimental Whale go.mod replaces MyGo with this relative module, so builds do not require a private patch to the global module cache.
