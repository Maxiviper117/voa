---- MODULE KeyedRows ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
Keys == {1,2,3}
VARIABLES alive, visible, order, focus, intended, dirty, subscriptions, patched, eligible, caret, intendedCaret
vars == <<alive,visible,order,focus,intended,dirty,subscriptions,patched,eligible,caret,intendedCaret>>
Init ==
 /\ alive = Keys
 /\ visible = Keys
 /\ order = <<1,2,3>>
 /\ focus = 0
 /\ intended = 0
 /\ dirty = {}
 /\ subscriptions = Keys
 /\ patched = {}
 /\ eligible = {}
 /\ caret = 0
 /\ intendedCaret = 0
Focus ==
 /\ \E k \in visible:
      /\ focus' = k
      /\ intended' = k
 /\ caret' = 0
 /\ intendedCaret' = 0
 /\ UNCHANGED <<alive,visible,order,dirty,subscriptions,patched,eligible>>
Reorder ==
 /\ order' = <<order[3],order[2],order[1]>>
 /\ focus' = IF Mode = 1 /\ focus # 0 /\ focus # 2 THEN 4-focus ELSE focus
 /\ caret' = IF Mode = 4 THEN 0 ELSE caret
 /\ UNCHANGED <<alive,visible,intended,dirty,subscriptions,patched,eligible,intendedCaret>>
Filter ==
 /\ visible' = (visible \ {2})
 /\ focus' = IF focus = 2 THEN 0 ELSE focus
 /\ intended' = IF intended = 2 THEN 0 ELSE intended
 /\ UNCHANGED <<alive,order,dirty,subscriptions,patched,eligible,caret,intendedCaret>>
MoveCaret ==
 /\ focus \in visible
 /\ caret' = IF caret = 0 THEN 1 ELSE 0
 /\ intendedCaret' = caret'
 /\ UNCHANGED <<alive,visible,order,focus,intended,dirty,subscriptions,patched,eligible>>
Edit ==
 /\ focus \in visible
 /\ dirty' = dirty \cup {focus}
 /\ UNCHANGED <<alive,visible,order,focus,intended,subscriptions,patched,eligible,caret,intendedCaret>>
Remove ==
 /\ \E k \in alive:
      /\ alive' = alive \ {k}
      /\ visible' = visible \ {k}
      /\ focus' = IF focus = k THEN 0 ELSE focus
      /\ intended' = IF intended = k THEN 0 ELSE intended
      /\ subscriptions' = IF Mode = 2 THEN subscriptions ELSE subscriptions \ {k}
      /\ dirty' = IF Mode = 2 THEN dirty ELSE dirty \ {k}
      /\ UNCHANGED <<patched,eligible,caret,intendedCaret>>
 /\ UNCHANGED order
Flush ==
 /\ patched' = IF Mode = 3 THEN alive ELSE dirty \cap visible
 /\ eligible' = dirty \cap visible
 /\ dirty' = {}
 /\ UNCHANGED <<alive,visible,order,focus,intended,subscriptions,caret,intendedCaret>>
Next == Focus \/ Reorder \/ Filter \/ MoveCaret \/ Edit \/ Remove \/ Flush
Spec == Init /\ [][Next]_vars
FocusByID == focus = intended
CaretByID == caret = intendedCaret
FocusVisible == focus = 0 \/ focus \in visible
NoLeakedSubscription == subscriptions = alive /\ dirty \subseteq alive
NoUnrelatedPatch == patched = eligible
====
