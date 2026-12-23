------------------------- MODULE Renderer -------------------------
EXTENDS Naturals
VARIABLES policy, backend, scene, visible, valid, skipped, forced
vars == <<policy, backend, scene, visible, valid, skipped, forced>>
Init == /\ policy \in {"auto","cpu","gpu"}
        /\ backend = "start" /\ scene = 0 /\ visible = 0
        /\ valid = FALSE /\ skipped = FALSE /\ forced = TRUE
Select == /\ backend = "start"
          /\ \E hardware \in BOOLEAN :
               backend' = IF policy = "cpu" THEN "cpu"
                          ELSE IF hardware THEN "gpu"
                          ELSE IF policy = "auto" THEN "cpu" ELSE "failed"
          /\ UNCHANGED <<policy,scene,visible,valid,skipped,forced>>
Damage == /\ backend \in {"cpu","gpu"}
          /\ scene' \in {scene,1-scene}
          /\ valid' = FALSE /\ skipped' = FALSE /\ forced' = TRUE
          /\ UNCHANGED <<backend,policy,visible>>
Loss == /\ backend = "gpu"
        /\ backend' = IF policy = "auto" THEN "cpu" ELSE "failed"
        /\ valid' = FALSE /\ skipped' = FALSE /\ forced' = TRUE
        /\ UNCHANGED <<policy,scene,visible>>
Draw == /\ backend \in {"cpu","gpu"}
        /\ \E capture \in BOOLEAN :
             /\ skipped' = (valid /\ scene = visible /\ ~capture)
             /\ forced' = (~valid \/ capture)
        /\ visible' = IF skipped' THEN visible ELSE scene
        /\ valid' = TRUE /\ UNCHANGED <<backend,policy,scene>>
Next == Select \/ Damage \/ Loss \/ Draw \/ (backend = "failed" /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Safe == /\ (policy = "gpu" => backend # "cpu")
        /\ (policy = "cpu" => backend # "gpu")
        /\ (valid => (visible = scene /\ backend \in {"cpu","gpu"}))
        /\ (skipped => (valid /\ ~forced))
===================================================================
