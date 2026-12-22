---- MODULE Atlas ----
EXTENDS Naturals, FiniteSets
CONSTANT Mode
Keys == {"font16_A","font32_A","icon16"}
Slots == 1..2
VARIABLES cache, history, lastKey, lastSlot, tint, uploads
vars == <<cache,history,lastKey,lastSlot,tint,uploads>>
Init ==
 /\ cache = [k \in Keys |-> 0]
 /\ history = cache
 /\ lastKey = "font16_A"
 /\ lastSlot = 0
 /\ tint = 0
 /\ uploads = 0
Used == {cache[k] : k \in Keys} \ {0}
Miss ==
 /\ \E k \in Keys:
     /\ cache[k] = 0
     /\ \E s \in Slots \ Used:
        /\ cache' = [cache EXCEPT ![k] = IF Mode = 1 /\ Cardinality(Used) > 0 THEN CHOOSE v \in Used : TRUE ELSE s]
        /\ history' = [history EXCEPT ![k] = s]
        /\ lastKey' = k
        /\ lastSlot' = s
 /\ uploads' = uploads + 1
 /\ UNCHANGED tint
Hit ==
 /\ \E k \in Keys:
    /\ cache[k] # 0
    /\ lastKey' = k
    /\ lastSlot' = cache[k]
 /\ uploads' = IF Mode = 2 /\ uploads < 3 THEN uploads + 1 ELSE uploads
 /\ UNCHANGED <<cache,history,tint>>
Recolor ==
 /\ tint' = 1-tint
 /\ uploads' = IF Mode = 3 /\ uploads < 3 THEN uploads+1 ELSE uploads
 /\ UNCHANGED <<cache,history,lastKey,lastSlot>>
Full ==
 /\ Cardinality(Used) = Cardinality(Slots)
 /\ \E k \in Keys:
     /\ cache[k] = 0
     /\ lastKey' = k
 /\ lastSlot' = 0
 /\ UNCHANGED <<cache,history,tint,uploads>>
Next == Miss \/ Hit \/ Recolor \/ Full
Spec == Init /\ [][Next]_vars
NoAlias == \A a,b \in Keys: (a # b /\ cache[a] # 0 /\ cache[b] # 0) => cache[a] # cache[b]
StableLocation == cache = history
UploadOnce == uploads = Cardinality(Used)
====
