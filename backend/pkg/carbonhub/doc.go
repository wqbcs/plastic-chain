// Package carbonhub provides the carbon inclusion (碳普惠) integration layer
// for PlastiChain. It aggregates carbon reduction data from external platforms
// (Didi, Tencent Maps, Alipay, etc.) using OAuth2.0 authorization and
// unifies emission factors via methodology standards (DB11/T 3043, Shenzhen
// methodology, etc.).
//
// Architecture:
//   adapter/  — Third-party platform adapters (Didi, Tencent, Alipay)
//   methodology/ — Carbon reduction calculation standards
//   oauth/    — OAuth2.0 authorization flow
package carbonhub
