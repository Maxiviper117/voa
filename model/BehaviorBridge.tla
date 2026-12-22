---- MODULE BehaviorBridge ----
EXTENDS Naturals
CONSTANT Mode
VARIABLES epoch, rev, enabled, visible, allow, target, pending, checked, good
vars == <<epoch,rev,enabled,visible,allow,target,pending,checked,good>>
Init ==
 /\ epoch=1 /\ rev=1 /\ enabled=TRUE /\ visible=TRUE /\ allow=TRUE
 /\ target=1 /\ pending= <<0,0,0>> /\ checked=FALSE /\ good=TRUE
Capture ==
 /\ pending= <<0,0,0>>
 /\ visible
 /\ pending'= <<target,epoch,rev>>
 /\ UNCHANGED <<epoch,rev,enabled,visible,allow,target,checked,good>>
External ==
 /\ rev<4
 /\ rev'=rev+1 /\ checked'=~checked
 /\ UNCHANGED <<epoch,enabled,visible,allow,target,pending,good>>
Replace ==
 /\ epoch<3
 /\ epoch'=epoch+1 /\ rev'=1 /\ checked'=FALSE
 /\ UNCHANGED <<enabled,visible,allow,target,pending,good>>
ToggleEnabled ==
 /\ rev<4
 /\ enabled'=~enabled /\ rev'=rev+1
 /\ UNCHANGED <<epoch,visible,allow,target,pending,checked,good>>
ToggleVisible ==
 /\ rev<4
 /\ visible'=~visible /\ rev'=rev+1
 /\ UNCHANGED <<epoch,enabled,allow,target,pending,checked,good>>
TogglePolicy ==
 /\ allow'=~allow
 /\ UNCHANGED <<epoch,rev,enabled,visible,target,pending,checked,good>>
Reorder ==
 /\ UNCHANGED vars
Human ==
 /\ enabled /\ visible /\ rev<4
 /\ checked'=~checked /\ rev'=rev+1
 /\ UNCHANGED <<epoch,enabled,visible,allow,target,pending,good>>
Fresh == (pending = <<target,epoch,rev>>)
CanAct == ((Fresh \/ Mode=1) /\ (allow \/ Mode=2) /\ enabled /\ visible)
AgentApply ==
 /\ pending # <<0,0,0>>
 /\ rev<4
 /\ CanAct
 /\ checked'=~checked
 /\ rev'=rev+1
 /\ good'=(Fresh /\ allow /\ enabled /\ visible)
 /\ pending'= <<0,0,0>>
 /\ UNCHANGED <<epoch,enabled,visible,allow,target>>
AgentReject ==
 /\ pending # <<0,0,0>>
 /\ ~CanAct
 /\ pending'= <<0,0,0>>
 /\ UNCHANGED <<epoch,rev,enabled,visible,allow,target,checked,good>>
Next == Capture \/ External \/ Replace \/ ToggleEnabled \/ ToggleVisible \/ TogglePolicy \/ Human \/ AgentApply \/ AgentReject \/ Reorder
Spec == Init /\ [][Next]_vars
ActionSafety == good
====
