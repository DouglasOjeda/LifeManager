import { z } from "zod";

// Zod probes for eval support with Function("") the first time it parses an
// object, and the production CSP blocks that (and reports it on every load).
// jitless skips the probe; nothing else changes. main.tsx imports this
// first, before anything builds a schema.
z.config({ jitless: true });
