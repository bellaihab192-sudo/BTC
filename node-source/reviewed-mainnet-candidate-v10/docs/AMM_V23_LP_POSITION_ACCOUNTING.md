# BTC V23 — canonical LP position accounting

V23 adds `Chain.AMMLPPositionChecked(address, poolID)`. It derives the holder's
confirmed LP share balance, total pool LP supply, and floor-rounded pro-rata
claims on both reserve assets directly from canonical UTXOs. It uses the
checked reserve view and rejects unknown pools, unfunded/inconsistent pools,
and arithmetic overflow.

Swap fees are currently retained in pool reserves by the existing constant-
product swap transition. Consequently, the reserve claim reported here
reflects the holder's pro-rata economic participation in retained fees as the
reserves grow. V23 does **not** create separately claimable fee rewards, pay
fee UTXOs to LP holders, or add a fee-claim transaction.

The position view is informational only. Consensus-authorized withdrawals
remain governed by `pool_remove`; the query does not reserve funds or authorize
spending. Values are integer base units and are rounded down independently.

This is development software, not an audited or deployed mainnet protocol.
Do not deposit real funds.
