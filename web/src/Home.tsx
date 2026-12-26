import { AppStoreLink } from './Layout'
import { Plans } from './Plans'
import { Scene } from './Scene'

const STEPS = [
  ['Tap when you park', 'Check the sign, tell the app when you have to move by, and you’re covered. It reminds you before your time is up.'],
  ['Cop a fine anyway?', 'It happens. Take a photo of the fine, or the towing yard’s receipt, and send it in from the app.'],
  ['Your mates chip in', 'Every member pays a little each month. That money pays your fine, straight to the council or the towing yard.'],
]

const COVERED = [
  'Expired meter and overstay fines',
  'Loading zone and no-stopping fines, on Medium and Large',
  'Towing and holding yard fees, on Large',
]
const NEVER = ['Disability bays', 'School zones', 'Blocked driveways', 'A fine from before you tapped to park', 'Speeding, red lights and anything else that isn’t parking']

export function Home() {
  return (
    <>
      <section className="hero wrap">
        <div className="hero-text">
          <h1>Copped a fine?<br />Mates chip in.</h1>
          <p className="lead">Tap when you park. Get a ticket while you’re covered and your mates chip in for the cost.</p>
          <AppStoreLink />
        </div>
        <Scene />
      </section>

      <section id="how" className="band">
        <div className="wrap">
          <h2>How it works</h2>
          <ol className="steps">
            {STEPS.map(([title, text], i) => (
              <li key={title}>
                <div className="sign"><div><span>{i + 1}</span></div></div>
                <h3>{title}</h3>
                <p>{text}</p>
              </li>
            ))}
          </ol>
        </div>
      </section>

      <section id="prices" className="wrap">
        <h2>Pick your cover</h2>
        <p className="lead">Three sizes. The more you chip in, the more your mates cover.</p>
        <Plans />
      </section>

      <section id="covered" className="wrap">
        <h2>What’s covered</h2>
        <div className="two">
          <div className="plan">
            <h3>Covered</h3>
            <ul className="ticks">{COVERED.map((t) => <li key={t}>{t}</li>)}</ul>
            <p className="muted">While you’re tapped in, up to your size’s limit.</p>
          </div>
          <div className="plan">
            <h3>Never covered</h3>
            <ul className="crosses">{NEVER.map((t) => <li key={t}>{t}</li>)}</ul>
            <p className="muted">On any size. Park there and it’s on you.</p>
          </div>
        </div>
      </section>

      <section className="band end">
        <div className="wrap">
          <h2>Park like you’ve got mates</h2>
          <AppStoreLink light />
        </div>
      </section>
    </>
  )
}
