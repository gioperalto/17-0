# Tip jar setup

The results screen shows a tip jar only when all four Stripe Payment Links are configured. The game does not handle payments, attach draft information to the links, or store tips. Stripe handles checkout and receipts.

1. In the Stripe dashboard, create three one-time USD Payment Links for $1, $2 and $5. Create a fourth with **Customers choose what to pay** and a $1 USD minimum. Describe the payments as optional tips supporting the free 17–0 game, not charitable donations.
2. Review the customer-facing checkout, receipt and statement details before enabling the jar. See [Stripe account activation](https://docs.stripe.com/get-started/account/activate) and [Payment Links](https://docs.stripe.com/payment-links/create).
3. Add all four live links at once to the **17-0 app service** in Railway, not to Redis: `STRIPE_TIP_1_URL`, `STRIPE_TIP_2_URL`, `STRIPE_TIP_5_URL`, and `STRIPE_TIP_OTHER_URL`. Use the direct `https://buy.stripe.com/…` URLs without queries. Do not add any Stripe API keys or banking details to Railway.
4. After the deployment, finish a draft and check all four checkout destinations and amounts without submitting payment. Removing any one variable and redeploying hides the jar.
