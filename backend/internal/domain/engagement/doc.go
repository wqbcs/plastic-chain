// Package engagement models the retention-flywheel logic for 塑链's campus
// recycling loop — the behavioral core behind the 履历 growth engine. It is a
// PURE, framework-free package (no DB, no clock, no Gin) so every rule is
// unit-testable and can be reused by mini-program, admin, or any future client.
//
// Design is evidence-led, not invented:
//   - Streak resilience (grace period + freeze) counters the "novelty trap": a
//     single missed day must NOT collapse motivation (eGreenBadge 2026; ACM
//     DECS'25).
//   - Anti-cheat (daily XP cap + per-action cooldown) prevents "gaming the
//     system" where farming points raises pollution (Sustainability-Directory
//     "dark side of gamification"; mirrors GameifyKit's MaxDailyXp/Cooldown).
//   - Archetype classification + adaptive challenge selection targets the three
//     player psychographics (Competitors/Collectors/Casuals) and explicitly
//     ROTATES task kinds so the reward never goes stale (ACM DECS'25 novelty
//     trap; demographic-aware design).
//
// References (borrowed patterns, not code — most recycling repos are
// license-less/hackathon-grade): GameifyKit (MIT) streak+anti-cheat rules;
// Trophy UI (MIT) gamification UX; ACM DECS'25 campus study. See
// deliverables/塑链・改进清单与开源资产库.md §2.
package engagement
