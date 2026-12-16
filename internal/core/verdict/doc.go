// Package verdict applies verdict rules version 2 (ADR 0009): which evidence
// is valid, whether it is enough for a criterion's surface, the criterion
// rules C1 to C8, the run rules V1 to V6 and the gate.
//
// Every function is pure. Callers gather the facts (the evidence index, each
// file's measured SHA-256 and size, each attempt's window and whether it saw
// runtime errors) and the rules decide. Each outcome names the rule that
// fired, so a reviewer can see why a criterion or a run ended where it did.
//
// The model proposes; these rules decide. They can move a criterion away from
// verified, never towards it.
package verdict
