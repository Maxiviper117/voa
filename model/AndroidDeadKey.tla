---- MODULE AndroidDeadKey ----
EXTENDS Naturals
CONSTANT Fault
VARIABLES epoch, session, token, pending, pEpoch, pSession, pToken, pDevice, source, queued, qSession, qToken, qEpoch, qSource, used, bad, steps
vars == <<epoch,session,token,pending,pEpoch,pSession,pToken,pDevice,source,queued,qSession,qToken,qEpoch,qSource,used,bad,steps>>
Init == /\ epoch=1 /\ session=1 /\ token=1 /\ pending=FALSE /\ pEpoch=0 /\ pSession=0 /\ pToken=0 /\ pDevice=0 /\ source=0
        /\ queued=0 /\ qSession=0 /\ qToken=0 /\ qEpoch=0 /\ qSource=0 /\ used=FALSE /\ bad=FALSE /\ steps=0
Mark == /\ steps<8 /\ ~pending /\ pending'=TRUE
        /\ used'=FALSE /\ pEpoch'=epoch /\ pSession'=session /\ pToken'=token /\ pDevice'\in 1..2 /\ source'\in 0..1
        /\ bad'=(bad \/ Fault=1) /\ steps'=steps+1
        /\ UNCHANGED <<epoch,session,token,queued,qSession,qToken,qEpoch,qSource>>
Combine == /\ steps<8 /\ pending /\ queued=0
           /\ \E d \in 1..2, fallback \in BOOLEAN:
                /\ (d=pDevice \/ Fault=2)
                /\ ((pEpoch=epoch /\ pSession=session /\ (source=0 \/ pToken=token)) \/ Fault=3)
                /\ queued'=(IF fallback THEN 2 ELSE 1)
                /\ bad'=(bad \/ d#pDevice \/ pEpoch#epoch \/ pSession#session \/ (source=1 /\ pToken#token) \/ (fallback /\ Fault=4))
           /\ pending'=(Fault=5) /\ used'=TRUE /\ qSession'=session /\ qEpoch'=epoch /\ qToken'=token /\ qSource'=source
           /\ steps'=steps+1 /\ UNCHANGED <<epoch,session,token,pEpoch,pSession,pToken,pDevice,source>>
Cancel == /\ steps<8 /\ pending /\ pending'=FALSE /\ steps'=steps+1
          /\ UNCHANGED <<epoch,session,token,pEpoch,pSession,pToken,pDevice,source,queued,qSession,qToken,qEpoch,qSource,used,bad>>
Focus == /\ steps<8 /\ session'=session+1 /\ token'=token+1
         /\ pending'=(pending /\ Fault=3) /\ steps'=steps+1
         /\ UNCHANGED <<epoch,pEpoch,pSession,pToken,pDevice,source,queued,qSession,qToken,qEpoch,qSource,used,bad>>
Revise == /\ steps<8 /\ token'=token+1 /\ pending'=(pending /\ source=0)
          /\ steps'=steps+1 /\ UNCHANGED <<epoch,session,pEpoch,pSession,pToken,pDevice,source,queued,qSession,qToken,qEpoch,qSource,used,bad>>
Resize == /\ steps<8 /\ epoch'=epoch+1 /\ pending'=FALSE /\ queued'=0 /\ steps'=steps+1
          /\ UNCHANGED <<session,token,pEpoch,pSession,pToken,pDevice,source,qSession,qToken,qEpoch,qSource,used,bad>>
Poll == /\ steps<8 /\ queued#0
        /\ LET current == qEpoch=epoch /\ qSession=session /\ (qSource=0 \/ qToken=token)
           IN /\ queued'=0 /\ bad'=(bad \/ (~current /\ Fault=6))
        /\ steps'=steps+1 /\ UNCHANGED <<epoch,session,token,pending,pEpoch,pSession,pToken,pDevice,source,qSession,qToken,qEpoch,qSource,used>>
Wait == /\ steps<8 /\ steps'=steps+1 /\ UNCHANGED <<epoch,session,token,pending,pEpoch,pSession,pToken,pDevice,source,queued,qSession,qToken,qEpoch,qSource,used,bad>>
Next == Mark \/ Combine \/ Cancel \/ Focus \/ Revise \/ Resize \/ Poll \/ Wait \/ (steps=8 /\ UNCHANGED vars)
Spec == Init /\ [][Next]_vars
Correct == /\ ~bad /\ (pending => pEpoch=epoch /\ pSession=session /\ (source=0 \/ pToken=token)) /\ ~(pending /\ used)
====
