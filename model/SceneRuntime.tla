---- MODULE SceneRuntime ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES scene, shown, pending, good, acceptedStale
vars == <<scene,shown,pending,good,acceptedStale>>
Empty == <<0,0,0,0,"none">>
Init ==
 /\ scene = <<1,<<1,2>>,<<1,1>>,1,1>>
 /\ shown = scene
 /\ pending = Empty
 /\ good = TRUE
 /\ acceptedStale = FALSE
Present ==
 /\ shown' = scene
 /\ UNCHANGED <<scene,pending,good,acceptedStale>>
Reorder ==
 /\ scene[1] < 4
 /\ scene' = <<scene[1]+1,<<scene[2][2],scene[2][1]>>,scene[3],scene[4],scene[5]>>
 /\ UNCHANGED <<shown,pending,good,acceptedStale>>
FocusOther ==
 /\ scene[1] < 4
 /\ scene' = <<scene[1]+1,scene[2],scene[3],3-scene[4],scene[5]+1>>
 /\ UNCHANGED <<shown,pending,good,acceptedStale>>
Recreate ==
 /\ scene[1] < 4
 /\ scene' = <<scene[1]+1,scene[2],<<scene[3][1]+1,scene[3][2]>>,scene[4],scene[5]+1>>
 /\ UNCHANGED <<shown,pending,good,acceptedStale>>
Pointer ==
 /\ pending = Empty
 /\ pending' = <<shown[1],shown[2][1],shown[3][shown[2][1]],shown[5],"click">>
 /\ UNCHANGED <<scene,shown,good,acceptedStale>>
Keyboard ==
 /\ pending = Empty
 /\ pending' = <<shown[1],shown[4],shown[3][shown[4]],shown[5],"key">>
 /\ UNCHANGED <<scene,shown,good,acceptedStale>>
Handle ==
 /\ pending # Empty
 /\ LET id == pending[2]
        epochOK == pending[3] = scene[3][id]
        focusOK == (pending[5] = "click" \/ (pending[4] = scene[5] /\ id = scene[4]))
        allowed == ((epochOK \/ Mode = 3) /\ (focusOK \/ Mode = 2))
        resolved == IF Mode = 1 /\ pending[5] = "click" THEN scene[2][1] ELSE id
    IN /\ good' = (~allowed \/ (epochOK /\ focusOK /\ resolved = id))
       /\ acceptedStale' = (allowed /\ pending[1] < scene[1])
 /\ pending' = Empty
 /\ UNCHANGED <<scene,shown>>
Next == Present \/ Reorder \/ FocusOther \/ Recreate \/ Pointer \/ Keyboard \/ Handle
Spec == Init /\ [][Next]_vars
IdentitySafety == good
NoStaleAccepted == ~acceptedStale
====
