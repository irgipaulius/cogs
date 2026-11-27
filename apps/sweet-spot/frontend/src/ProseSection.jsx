export function ProseSection() {
  return (
    <article className="prose prose-stone max-w-none font-serif text-base leading-relaxed text-ink prose-headings:font-serif prose-headings:text-ink prose-a:text-accent">
      <h2>What this calculator does</h2>
      <p>
        For a rectangular room with rigid walls, standing waves occur at frequencies given by the Rayleigh
        formula. This page lists those modes up to your frequency cap, compares each to equal-temperament pitches
        in cents, and sketches the sound-pressure pattern for a selected mode.
      </p>

      <h2>Sustain, amps, and room modes</h2>
      <p>
        Guitarists like Gary Moore marked a stage spot where a bent note could feed back from the amp into the
        strings. That loop is dominated by loudspeaker coupling and gain, not by the room magically pumping energy
        into the guitar. Room modes still matter: at a mode frequency, pressure is stronger in some places and
        weaker in others, so the feedback threshold changes when you move.
      </p>

      <h2>Cube example (corrected)</h2>
      <p>
        A 2.08&nbsp;m cube is <em>not</em> tuned to A4 (440&nbsp;Hz). With c&nbsp;≈&nbsp;343&nbsp;m/s the lowest
        axial length mode is f&nbsp;=&nbsp;(c/2)/2.08&nbsp;≈&nbsp;82.5&nbsp;Hz (E2). Higher length orders hit
        E3, E4, and so on. A4 along one axis would need a length near 0.39&nbsp;m for n&nbsp;=&nbsp;1 — far from a
        real room.
      </p>

      <h2>Reading the chart</h2>
      <ul>
        <li>
          <strong>Blue / green / purple:</strong> axial, tangential, oblique (rule-of-thumb −3&nbsp;dB / −6&nbsp;dB
          vs axial is not computed here).
        </li>
        <li>
          <strong>Red ring:</strong> mode within your cent tolerance of a note.
        </li>
        <li>Frequency is on the horizontal axis; mode index order is not used.</li>
      </ul>

      <h2>References</h2>
      <ul>
        <li>
          <a href="https://amcoustics.com/tools/amroc" target="_blank" rel="noreferrer">
            AMROC
          </a>
        </li>
        <li>
          <a href="https://www.mcsquared.com/classic/metricmodes.htm" target="_blank" rel="noreferrer">
            McSquared room modes
          </a>
        </li>
        <li>
          <a href="https://amcoustics.com/articles/roommodes" target="_blank" rel="noreferrer">
            AMC Acoustics — room modes
          </a>
        </li>
        <li>
          <a href="https://mixbutton.com/music-tools/frequency-and-pitch/music-note-to-frequency-chart" target="_blank" rel="noreferrer">
            Note–frequency chart (ET)
          </a>
        </li>
      </ul>
    </article>
  );
}