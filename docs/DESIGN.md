# Budget Design (Iteration 1)

How the budget module looks and behaves. Tickets refer to this file for screens and rules. ARCHITECTURE.md covers how it is built; this file covers what it is.

## The idea

Douglas logs expenses by hand. That is the point, not a chore to automate away. The app opens on the current month and answers one question fast: **how am I doing against the plan?**

There is no bank import, no bank sync and no money moving between envelopes. The app is a plan plus a log, and a clear picture of the two side by side.

## Principles

1. **Fast entry beats everything.** Logging an expense on the phone takes about three taps plus typing the amount. If a screen slows entry down, it loses.
2. **Current month first.** The app always opens on this month.
3. **Drill down, never dead ends.** Month → parent category → subcategory → expense → detail. Every number you can see, you can tap to find out what is behind it.
4. **Months stay comparable.** Parent categories are fixed, so January and July always line up even if subcategories change.
5. **The app reports, you decide.** No rollover. Each month ends with "under plan by $X" or "over plan by $X" as a cue to move money to or from savings yourself. The app never moves money.

## Concepts

| Thing | What it is |
| --- | --- |
| **Expense** | One purchase or bill: amount, date, subcategory, account, description. Stored as a negative transaction. |
| **Income** | Money in: paycheck, refund, gift. Stored as a positive transaction under an income subcategory. |
| **Parent category** | One of 10 fixed expense groups the app seeds (plus one Income group). Can be renamed, cannot be deleted or added to. |
| **Subcategory** | Created by Douglas, always under one parent. Every expense uses a subcategory. Can be archived. |
| **Plan** | For a year: a planned amount per subcategory per month. Parents add up their subcategories automatically. |
| **Yearly item** | A subcategory planned as one yearly amount instead of monthly (car insurance, Costco membership). Shown as "used of yearly total". |
| **Account** | A label for where money came from: Chase Checking, Amex, Cash. Every expense picks one. No balances in iteration 1. |
| **Discount** | Optional on an expense: the original price before a sale or coupon. The amount is always what you actually paid; the difference is shown as **Discounts saved**. Not the same as the Savings category. |
| **Recurring expense** | A rule like "Rent, $1,500, 1st of every month". Either added automatically or waiting for a one tap confirm. |

### Parent categories (seeded, fixed)

Expense: **Housing, Food, Transportation, Utilities, Health, Personal, Entertainment, Giving, Savings, Other.**
Income: **Income.**

Each parent starts with a few suggested subcategories so the app is usable on day one (Food: Groceries, Restaurants, Coffee; Housing: Rent/Mortgage, Home Maintenance; and so on, listed in ticket 011). Douglas adds, renames and archives subcategories freely.

Why fixed parents: if March has "Groceries" and April splits it into "Costco" and "HEB", both still roll up into Food, so month to month and year views stay honest.

**Savings is a spending category on purpose.** Moving $500 to savings is logged as an expense under Savings. That way the plan accounts for it, and "over/under plan" means what you expect.

### Archiving

Archived subcategories disappear from the entry picker and the plan editor for future months, but still show in any past month that has expenses or a plan for them. Nothing is ever deleted if expenses point at it.

## Screens

Mobile first (iPhone, 390px wide). Desktop gets the same screens with more room.

### 1. Month (home)

```
┌─────────────────────────────────┐
│  ‹    December 2026    ›        │  arrows or swipe to change month
├─────────────────────────────────┤
│  Spent       $2,140 of $3,000   │
│  ████████████████░░░░░░  71%    │
│  Income      $4,200 of $4,200   │
│  On track: $860 left this month │  result line
│  Discounts saved this month $42 │  only when > 0
├─────────────────────────────────┤
│  Housing      $1,500 / $1,500 ▓ │
│  Food           $300 / $500   ▓ │
│  Transport      $180 / $150   ▓ │  red: over plan
│  ...                            │
├─────────────────────────────────┤
│  Yearly items                   │
│  Car insurance  $600 / $1,200   │
├─────────────────────────────────┤
│  2 recurring to confirm  ›      │  only when there are some
└─────────────────────────────────┘
                              (+)   big add button, every screen
```

- **Spent** = all expenses this month in monthly planned subcategories. **Planned** = sum of monthly plans. Yearly items are excluded from these totals and shown in their own card (otherwise the month you pay car insurance looks like a disaster).
- **Result line:**
  - Current month: "$860 left this month" or "$80 over plan so far".
  - Past month: "Finished $120 under plan" (green) or "Finished $80 over plan" (red), with a hint: "Consider moving it to savings" / "Consider covering it from savings".
  - Future month: "Planned: $3,000 spending, $4,200 income".
- **Income line:** actual income vs planned income. Below it, if planned spending is more than planned income, a warning: "Plan spends $200 more than planned income." Tap the Income line to see the month's income entries (the same list as screen 3); each opens its detail, where it can be edited or deleted. Income has no parent screen, so this is the only way into it.
- **Parent bars:** one per parent with any plan or activity this month, in fixed order. Neutral until 100%, red when over. Parents with no plan and no spending are hidden behind "Show all".
- **Discounts saved:** sum of (original price minus paid) for this month's expenses that have an original price. Tap it to see those expenses. Called "Discounts saved" everywhere so it never gets confused with the Savings category. It does not change spending, plan or the result line; it is a fun stat.
- **Uncategorized does not exist:** every expense must have a subcategory, so there is nothing to clean up.

### 2. Parent category

Tap "Food":
```
  ‹ Food · December 2026
  $300 of $500                ▓▓▓▓▓▓░░░░
  ─────────────────────────────────
  Groceries      $220 / $350  ▓▓▓▓▓░░
  Restaurants     $65 / $100  ▓▓▓▓▓▓░
  Coffee          $15 / $50   ▓▓░░░░░
  ─────────────────────────────────
  All Food expenses (14)  ›
```

### 3. Expense list

Tap "Groceries" (or "All Food expenses"): expenses for that subcategory and month, newest first, grouped by day. Each row: description, account (small), amount. Total at the top.

### 4. Expense detail

Tap an expense:
```
  ‹ Groceries
         $45.12
  HEB weekly shop
  ─────────────────────
  Date       Wed, Dec 3, 2026
  Category   Food › Groceries
  Account    Amex Blue Cash
  Original   $52.00 (saved $6.88)   only when set
  Notes      —
  Recurring  (shows rule name if it came from one)
  ─────────────────────
  [ Edit ]        [ Delete ]
```
Edit opens the same form as quick add, filled in.

### 5. Quick add (the + button)

Bottom sheet, opens instantly:
```
  Expense | Income             (toggle, Expense default)
  $ [ 45.12        ]           (autofocus, decimal keypad)
  [Groceries] [Coffee] [Gas] [Restaurants] [More…]   (recent subcategories as chips)
  Account: Amex ▾   Date: Today ▾   Description: ______
                    [ Save ]
```
- **Three taps:** tap +, type amount, tap a subcategory chip, tap Save. Account defaults to the last account used for that subcategory (falls back to last used overall). Date defaults to today. Description is optional.
- Chips show the 6 most used subcategories in the last 60 days. "More…" opens a searchable picker grouped by parent.
- After saving: short toast "Saved $45.12 to Groceries · Undo", sheet closes, numbers update.
- If opened from inside a parent or subcategory screen, that category is preselected.
- **Discount:** a collapsed "More" link under the main row reveals Notes and "Original price". Closed by default, so it never adds taps to the normal path. When an original price is typed, the sheet shows "You saved $6.88" live. The toast then reads "Saved $45.12 · Groceries · $6.88 off".

### 6. Plan (yearly)

`Plan 2027` screen, reached from the month screen and from Settings.
```
  Plan 2027                         [Copy from 2026]
  Monthly income   $4,200 ▸ (edit per month)
  ─────────────────────────────────────────────
  Food                         $500/mo
    Groceries       $350  [Same every month ▾]
    Restaurants     $100
    Coffee           $50
  Transportation               $150/mo
    Gas             $150
  ...
  Yearly items
    Car insurance  $1,200 / year
  ─────────────────────────────────────────────
  Total planned spending  $3,000/mo · Income $4,200/mo
```
- Each subcategory has one amount applied to all 12 months by default. "Vary by month" expands it into 12 fields (December gifts, summer travel).
- A subcategory can be switched between monthly and yearly planning.
- "Copy from 2026" copies all amounts into the new year; empty years show this button front and center.
- Planned income works the same way, under the Income parent.

### 7. Year view

Table: rows are parent categories (tap to expand to subcategories), columns are months, each cell "actual / planned" and red when over. Last column is the year total. On phone it scrolls horizontally with the category column pinned. A final row shows the monthly result (under/over), and below it a **Discounts saved** row per month with a year total.

### 8. Recurring

List of recurring rules: name, amount, subcategory, account, schedule, mode.
- **Schedule:** monthly on day N (days past the month end clamp to the last day), or yearly on a date.
- **Mode:** *Auto* (the expense is added on its date) or *Confirm* (shows up on the month screen as "2 recurring to confirm"; one tap to confirm as is, or tap to adjust the amount first, or skip).
- Created from Settings, or from an expense detail: "Make recurring".

### 9. Settings

Accounts (name, type, archive), Categories (rename parents, add/rename/archive subcategories, choose monthly or yearly planning), Recurring, Profile/Logout.

## Accounts: labels only, on purpose

Every expense records which account paid it, so you can filter and see it in the detail. But iteration 1 shows **no account balances**. Honest reason: balances need transfers. Paying the credit card from checking is not new spending; if both the card purchases and the card payment count as expenses, spending gets counted twice. Getting that right means transfers, starting balances and reconciliation, which is real work and not the fun part. Iteration 2 can add real balances on top of the same data.

Practical rule for now: log the purchase (on the credit card), do not log the credit card payment.

## Iteration 2 ideas

Real account balances with transfers, quick add from an iPhone Shortcut / Siri, receipts as photos, search across all expenses, charts of a category over time, Rayna's read only login, CSV export.
