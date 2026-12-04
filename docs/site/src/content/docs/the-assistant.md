---
title: The assistant
description: Ask why something happened from any page. The assistant looks with your access, can only suggest changes for you to approve, and runs on your own AI key within a monthly cap.
---

**What you will do:** set up the assistant with an Anthropic or OpenRouter key and a monthly cap, ask it about your apps and servers, and use its shortcuts on charts, alerts, failed deploys and log lines.

The assistant reads what you can see in the dashboard and answers in plain words. It looks, and it never changes anything by itself: it cannot deploy, restart or edit. When one change would cure what it found (more memory for a part, or a restart), and your role may make it, it can suggest it as a card under its answer. The card says which app and environment, and what changes, from what to what. Nothing happens until you press **Apply**, and Apply asks first: it says what will happen and lists any changes already waiting on that part, so you can deploy them all or apply only the memory change. It then makes the same change the settings pages do, as you, and Activity records it as yours. **Not now** turns it down. A card you applied or turned down cannot be applied again. For anything else it says what and where you can do it.

## Before you start

- To set it up you need to be an **owner or admin** of the workspace. Every member can ask once it is on.
- A key from **Anthropic** (console.anthropic.com) or **OpenRouter** (openrouter.ai/keys). An Anthropic key is billed per use, separately from a Claude.ai plan.
- The assistant must be allowed on the installation. It ships allowed; an instance admin can turn it off under **Settings, This installation**.

## Set it up

Every workspace starts with the assistant off. Nothing is sent anywhere until you set it up.

1. Open **Settings, AI assistant**.
2. Under **Provider**, choose **Anthropic (Claude)** or **OpenRouter**.
3. Paste the **Key**.
4. Choose the **Model**:
   - **Claude Sonnet 5.5**, the default, for everyday questions.
   - **Claude Haiku 5.5**, the quickest and cheapest.
   - **Claude Opus 5.5**, the deepest, which costs more.
5. Set the **Monthly cap, US dollars**. It starts at $20; the least is one cent.
6. Choose **Save and turn on**.

**What you should see:** the page says **On**, with the provider, the model and this month's spending.

The key is written once and kept sealed on the control server. It never reaches a browser again: the field stays empty and says *Saved. Paste a new key to replace it.* A key belongs to one provider, so changing the provider asks for a new key.

## Ask

1. Choose **Assistant** in the top bar, or press **Ctrl J** (**⌘J** on a Mac), on any page.
2. Type your question and choose **Ask**.

On a service's or a server's page, the dock says what it is about (for example *About booking-api*) and the question is about that. The assistant knows the page you are on (which app, server, environment or alert) without you saying so.

**What you should see:** a line for each thing it looks at (*Looked at 3 things, read only*), then the answer as it is written. Choose **Stop** to end an answer; what came before is kept.

- One question of yours runs at a time, and up to 30 an hour.
- A question looks at no more than 12 things and takes no more than 4 minutes. If it reaches either, it says what it found so far.
- Earlier conversations are under the clock button. Each person sees only their own. They are kept for 90 days after their last message.

On a screen narrower than a laptop the dock opens over the page; on a wide screen it sits beside it.

## Shortcuts

Once the assistant is on, these buttons ask for you:

- **Explain** on a service's or a server's charts (CPU, memory, disk, requests, errors, response time), for the time range on screen.
- **Explain** on a line in a service's kept logs. Hover the line to see it.
- **Investigate with AI** on an alert.
- **Debug with AI** on a failed deploy.

A shortcut sends what the page is about (which service, server, alert, deploy, chart and time range), never what is on your screen. The assistant then reads the details itself, the same way it does for any question.

## What it can and cannot see

It sees what **you** can see, and nothing more. It looks with your access, as if you were reading the dashboard yourself:

- A project you are not in cannot be found.
- **Viewers** do not read logs, so the assistant cannot read logs for a viewer either. It says so and looks at the service's status and recent changes instead.
- Variable **names** can be read; their values never.

Every look is written to the call log under **Settings, AI clients**, with the client **Stackstead assistant**: when, who, which tool, what it looked at, and how it ended. Owners and admins see the workspace's calls and the spending, not anyone's conversations.

## What is sent to the provider

**Sent:**
- the question you type;
- what the page is about: names and times, never what is on screen;
- what the tools read, cleaned of known secrets;
- the earlier messages of that conversation.

**Never sent:**
- secret values of variables and databases;
- your key, or anyone's password;
- anything the person asking may not see.

**Cleaning is best effort.** Log and deploy text is cleaned of the secrets Stackstead knows, shown as `[hidden]`. An app can still print a secret in a form nobody can guess, for example cut in half or encoded. Answers can be wrong; check before you act on one.

## The monthly cap

Every question's cost is counted against the workspace's cap. Owners and admins see this month's spending on **Settings, AI assistant** and at the foot of the dock. The month is counted in UTC.

- For Anthropic, Stackstead works out the cost from the tokens used and the model's price. With OpenRouter, OpenRouter reports each question's cost. If a model's price is not known, the spending says **at least** that amount.
- At the cap the assistant pauses: nobody in the workspace can ask until the month turns, or until an owner or admin raises the cap. A question running when the cap is reached finishes the step it is on and stops.
- Owners and admins are told once, by an alert (**Assistant paused: spending cap reached**) in the bell and through the workspace's notification channels. The alert ends by itself when the month turns or the cap is raised.

Setting the cap below this month's spending pauses the assistant at once.

## Turn it off

- **For the workspace:** on **Settings, AI assistant**, choose **Turn off**. Nobody in the workspace can ask until it is turned on again. The key, the cap and the conversations are kept.
- **For the installation:** an instance admin turns off **The assistant on this installation** under **Settings, This installation**. That stops every workspace at once. AI clients (MCP) have their own switch, under [Connect an AI](/connect-an-ai/).

## If something goes wrong

| What the dock says | What to do |
|---|---|
| The assistant is not set up in this workspace. | Ask an owner or admin to set it up under **Settings, AI assistant**. |
| Paused. This month's $20.00 is used. | Wait for the next month, or ask an owner or admin to raise the cap. |
| The AI provider refused the key. | An owner or admin pastes a new key under **Settings, AI assistant**. |
| Could not reach the AI provider. | The connection failed. A call that was already answered earlier in the question may still have been billed; the month's spend in Settings shows it. Try again in a moment. |
| The AI provider is busy or the key has reached its rate limit. | Try again in a moment. |
| A question of yours is still running. | Wait for it, or choose **Stop**, before asking another. |
