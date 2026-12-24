function createImportWizard(panel, reviewTitle) {
  const title = panel.querySelector('h1');
  const initialTitle = title.textContent;
  const steps = panel.querySelectorAll('.wizard-steps li');
  const form = panel.querySelector('form');
  const file = form.querySelector('input[type=file]');
  const output = form.querySelector('output');
  const placeholder = output.textContent;
  const cancel = form.querySelector('button[type=button]');

  file.addEventListener('change', () => {
    output.textContent = file.files[0]?.name || placeholder;
    panel.querySelector('[role=alert]').replaceChildren();
  });

  function setStep(number) {
    title.textContent = number === 1 ? initialTitle : reviewTitle;
    steps.forEach((step, index) => {
      const current = index + 1 === number;
      step.classList.toggle('current', current);
      step.classList.toggle('complete', index + 1 < number);
      if (current) step.setAttribute('aria-current', 'step');
      else step.removeAttribute('aria-current');
    });
    title.focus();
  }

  form.addEventListener('reset', () => {
    output.textContent = placeholder;
  });
  return { setStep, cancel };
}
