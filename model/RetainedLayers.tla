---- MODULE RetainedLayers ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES leafVersion, parentVersion, visible, rootAt, leafCache, parentCache, shown, expected
vars == <<leafVersion, parentVersion, visible, rootAt, leafCache, parentCache, shown, expected>>
Empty == <<0,0,FALSE>>
Init == /\ leafVersion=1 /\ parentVersion=1 /\ visible=TRUE /\ rootAt=0
        /\ leafCache=0 /\ parentCache=Empty
        /\ shown= <<0,Empty>> /\ expected= <<0,Empty>>

ChangeLeaf == /\ leafVersion<3 /\ leafVersion'=leafVersion+1
              /\ UNCHANGED <<parentVersion,visible,rootAt,leafCache,parentCache,shown,expected>>
ChangePlacement == /\ parentVersion<3 /\ parentVersion'=parentVersion+1
                   /\ UNCHANGED <<leafVersion,visible,rootAt,leafCache,parentCache,shown,expected>>
ChangeVisibility == /\ parentVersion<3 /\ parentVersion'=parentVersion+1 /\ visible'=~visible
                    /\ UNCHANGED <<leafVersion,rootAt,leafCache,parentCache,shown,expected>>
MoveRoot == /\ rootAt' \in 0..2 /\ rootAt'#rootAt
            /\ UNCHANGED <<leafVersion,parentVersion,visible,leafCache,parentCache,shown,expected>>

Frame ==
    /\ LET newLeaf == IF leafCache=0 \/ (leafCache#leafVersion /\ Mode#4) THEN leafVersion ELSE leafCache
           desiredChild == IF visible THEN newLeaf ELSE 0
           mustBuild == parentCache=Empty \/
                        (parentCache[1]#parentVersion /\ Mode#2) \/
                        (visible /\ parentCache[2]#desiredChild /\ Mode#1)
           newParent == IF mustBuild THEN <<parentVersion,desiredChild,visible>> ELSE parentCache
       IN /\ leafCache'=newLeaf /\ parentCache'=newParent
          /\ shown'= <<IF Mode=3 THEN shown[1] ELSE rootAt,newParent>>
          /\ expected'= <<rootAt,<<parentVersion,IF visible THEN leafVersion ELSE 0,visible>>>>
    /\ UNCHANGED <<leafVersion,parentVersion,visible,rootAt>>

Next == ChangeLeaf \/ ChangePlacement \/ ChangeVisibility \/ MoveRoot \/ Frame
Spec == Init /\ [][Next]_vars
FreshPresentation == shown=expected
====
