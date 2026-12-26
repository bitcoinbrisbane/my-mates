import type { ReactNode } from 'react'

// Both pages are drafts in plain words. They say what the app does today and
// have not been checked by a lawyer: the note at the top stays until they are.
function Page({ title, children }: { title: string; children: ReactNode }) {
  return (
    <article className="wrap legal">
      <h1>{title}</h1>
      <p className="draft" role="note">This page is a draft. It will change before Mates Parking opens to members.</p>
      {children}
    </article>
  )
}

export function Privacy() {
  return (
    <Page title="Privacy">
      <p className="lead">We keep what we need to cover your parking and pay your fines, and nothing else.</p>
      <h2>What we keep</h2>
      <ul>
        <li><strong>You:</strong> your name.</li>
        <li><strong>Your car:</strong> its number plate and the state or territory that issued it.</li>
        <li><strong>Your parking:</strong> where you told us you parked, when you started, when you had to move by and when you left.</li>
        <li><strong>Your claims:</strong> what the fine was for, who issued it, its number, the amount, when it happened and when it is due.</li>
        <li><strong>Your cover:</strong> the size you chose and how many parks a month.</li>
      </ul>
      <h2>What we don’t keep</h2>
      <ul>
        <li>A password. You sign in with a passkey, which stays on your phone.</li>
        <li>Your location. The app knows where you parked only because you typed it in.</li>
      </ul>
      <h2>Who sees it</h2>
      <p>You see your own details. The people who review claims see claims, the car that was parked and the fine. When a claim is approved, the council or towing yard is paid with the details on the fine.</p>
      <p>We don’t sell your details or use them for advertising.</p>
      <h2>Changing or removing it</h2>
      <p>You can change your car and your cover in the app. A parking session and a claim keep the car and cover they started with, so the record of a fine stays true.</p>
    </Page>
  )
}

export function Terms() {
  return (
    <Page title="Terms">
      <p className="lead">The rules, in plain words.</p>
      <h2>How cover works</h2>
      <ul>
        <li>You’re covered from when you tap to start parking until you tap that you’ve moved your car.</li>
        <li>A fine from outside that time isn’t covered.</li>
        <li>Each park uses one of your parks for the month. They reset on the 1st.</li>
        <li>You can make two claims in any 12 months. A declined claim doesn’t count.</li>
      </ul>
      <h2>What a claim pays</h2>
      <ul>
        <li>Your size sets which fines are covered and the most paid each time.</li>
        <li>A claim uses the car and the size you had when you parked. Changing either afterwards doesn’t change that claim.</li>
        <li>A fine can be claimed once.</li>
        <li>If a fine is more than your size pays, you pay us the rest first, within 7 days of us asking, or sooner if the fine is due before then. Then we pay the whole fine. If you don’t pay your part in time, we don’t pay the fine and it stays yours to pay.</li>
        <li>Approved fines are paid to the council or towing yard. Money is never paid to members.</li>
      </ul>
      <h2>If you want to dispute a fine</h2>
      <p>By asking us to pay a fine, you agree not to dispute it. If you want to dispute it, don’t ask us to pay. If we decline your claim, you’re free to dispute the fine.</p>
      <h2>Never covered</h2>
      <ul>
        <li>Disability bays, school zones and blocked driveways.</li>
        <li>Anything that isn’t a parking fine or a tow, such as speeding or a red light.</li>
      </ul>
      <h2>If a claim is declined</h2>
      <p>We tell you why. You can send the same fine in again if something was missing.</p>
    </Page>
  )
}
