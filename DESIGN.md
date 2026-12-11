---
name: Flow AI Agent
description: A calm, trustworthy operations app with restrained Liquid Glass depth.
colors:
  warm-ground: "#f6f5f4"
  ink: "#1b1319"
  ink-secondary: "#454e51"
  slate: "#5c686d"
  yellow: "#ffcc00"
  green: "#1c7444"
  amber: "#855600"
  red: "#b42318"
typography:
  body:
    fontFamily: "Inter, Noto Sans Thai, system-ui, sans-serif"
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.5
  page-title:
    fontFamily: "Inter, Noto Sans Thai, system-ui, sans-serif"
    fontSize: "1.75rem"
    fontWeight: 650
    lineHeight: 1.2
rounded:
  sm: "10px"
  md: "15px"
  pill: "999px"
spacing:
  sm: "8px"
  md: "16px"
  lg: "24px"
components:
  button-primary:
    backgroundColor: "{colors.yellow}"
    textColor: "{colors.ink}"
    rounded: "{rounded.pill}"
    height: "42px"
    padding: "0 18px"
  frosted-panel:
    backgroundColor: "rgba(255, 255, 255, 0.76)"
    textColor: "{colors.ink}"
    rounded: "{rounded.md}"
    padding: "22px 24px"
---

## Overview

An everyday work surface for a small business owner: clear, composed, and dependable. Gemini-inspired spacing and translucent surfaces combine with AA&CC yellow and slate. Liquid Glass adds depth only where a surface needs separation from the ambient background; it never softens text or controls.

**The Spacious Canvas Rule.** Let the work area breathe. Float the navigation and the sign-in surface over a quiet canvas, then keep cards and actions grouped around a clear next step.

## Colors

The warm ground (#f6f5f4) carries faint yellow and slate light. Ink (#1b1319) and secondary ink (#454e51) carry all essential copy. AA&CC yellow (#ffcc00) is reserved for primary actions and selected states. Green, amber, and red always appear with a label or icon, never by color alone.

## Typography

Use Inter with Noto Sans Thai fallback throughout. Keep page titles compact and strong; body and instructions use a calm 1.5 line height. Statuses, counts, and dates use tabular numerals. Avoid display fonts and gradient text.

## Layout

Use a narrow floating icon rail on desktop that expands to show labels. Chat opens after sign-in with a centered prompt and example requests. Overview gives owners shortcuts to setup, approvals, and activity, with the latest Brief beside the list of enabled assistants. On mobile, Chat, Activity, Approvals, and Brief stay in the bottom tab bar. More opens a sheet for Overview, assistants, and Connections. The sign-in screen uses a welcome area and a separate form panel.

## Elevation & Depth

Apply frosted translucency and backdrop blur to the rail, sign-in panel, and important work cards only. Use a fine light edge and a soft, offset shadow to separate those surfaces from the ambient ground. Inputs, labels, dense copy, and status text remain crisp and opaque. Provide a nearly opaque fallback when backdrop filters are unavailable.

**The Glass Boundary Rule.** If blur makes a label harder to read, that element does not get glass.

## Shapes

Work cards use a 15px radius, floating panels use 24–28px, and controls use pill buttons with 16px form fields. Keep controls familiar, with clear borders and visible keyboard focus. Use Lucide icons consistently at a 1.75 stroke.

## Components

- Primary buttons use AA&CC yellow with dark text, a pill silhouette, and a minimum height of 42px.
- Navigation is quiet by default; the selected item uses a translucent yellow tint and a subtle inset edge.
- Cards use a translucent white surface, a light edge, and restrained depth. Avoid nesting decorative panels.
- The product mark is Flow's original geometric F monogram, not an AI or automation glyph.
- Semantic badges pair their color with a short Thai label.

## Do's and Don'ts

- Do keep Thai instructions plain, concrete, and easy to scan.
- Do reserve glass for the few layers that need depth.
- Do keep contrast, keyboard focus, and reduced-motion behavior intact.
- Don't use generic AI motifs, neon gradients, or glowing halos as decoration.
- Don't blur content, forms, or error messages.
- Don't use glass to imply that an action is live or complete.
