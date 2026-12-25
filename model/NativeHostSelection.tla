---- MODULE NativeHostSelection ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES request, built, hint, xDisplay, legacy, policy, phase, owner, renderer, attempts
vars == <<request,built,hint,xDisplay,legacy,policy,phase,owner,renderer,attempts>>
Init == /\ request \in {"native","auto","wayland","x11"}
        /\ built \in BOOLEAN /\ hint \in BOOLEAN /\ xDisplay \in BOOLEAN /\ legacy \in BOOLEAN
        /\ policy \in {"cpu","auto","gpu"}
        /\ phase="start" /\ owner="none" /\ renderer="none" /\ attempts=0
Start == /\ phase="start"
         /\ phase'=IF request="wayland" \/ (request \in {"native","auto"} /\ hint /\ (built \/ Mode=1)) THEN "wl" ELSE "x11"
         /\ UNCHANGED <<request,built,hint,xDisplay,legacy,policy,owner,renderer,attempts>>
OpenWayland == /\ phase="wl"
               /\ attempts'=attempts+1
               /\ \E succeeded \in BOOLEAN:
                    IF succeeded /\ (built \/ Mode=1) THEN
                       /\ owner'="wl" /\ phase'="render"
                    ELSE
                       /\ owner'="none"
                       /\ phase'=IF (request\in {"native","auto"} \/ Mode=2) /\ xDisplay THEN "x11"
                                  ELSE IF request="auto" /\ (legacy \/ Mode=5) /\ policy#"gpu" THEN "legacy" ELSE "failed"
               /\ UNCHANGED <<request,built,hint,xDisplay,legacy,policy,renderer>>
OpenX11 == /\ phase="x11"
           /\ \E succeeded \in BOOLEAN:
                IF succeeded /\ xDisplay THEN
                   /\ owner'="x11" /\ phase'="render"
                ELSE
                   /\ owner'="none"
                   /\ phase'=IF request="auto" /\ (legacy \/ Mode=5) /\ policy#"gpu" THEN "legacy" ELSE "failed"
           /\ UNCHANGED <<request,built,hint,xDisplay,legacy,policy,renderer,attempts>>
Legacy == /\ phase="legacy" /\ owner'="sdl" /\ renderer'="cpu" /\ phase'="done"
          /\ UNCHANGED <<request,built,hint,xDisplay,legacy,policy,attempts>>
Renderer == /\ phase="render"
            /\ \E qualified \in BOOLEAN:
                 IF policy="cpu" THEN
                    /\ renderer'="cpu" /\ phase'="done" /\ UNCHANGED attempts
                 ELSE IF qualified THEN
                    /\ renderer'="gpu" /\ phase'="done" /\ UNCHANGED attempts
                 ELSE IF policy="auto" \/ Mode=3 THEN
                    /\ renderer'="cpu" /\ phase'="done"
                    /\ attempts'=IF Mode=4 /\ owner="wl" THEN attempts+1 ELSE attempts
                 ELSE
                    /\ renderer'="none" /\ phase'="failed" /\ UNCHANGED attempts
            /\ UNCHANGED <<request,built,hint,xDisplay,legacy,policy,owner>>
Next == Start \/ OpenWayland \/ OpenX11 \/ Legacy \/ Renderer \/ UNCHANGED vars
Spec == Init /\ [][Next]_vars
Correct == /\ (owner="wl" => built /\ request#"x11")
           /\ (request="wayland" => owner \in {"none","wl"})
           /\ (policy="gpu" => renderer#"cpu")
           /\ (owner="sdl" => legacy /\ request="auto")
           /\ attempts<=1
====
