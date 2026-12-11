import nx from '@nx/eslint-plugin';

export default [
  {
    plugins: { '@nx': nx },
    rules: {
      '@nx/enforce-module-boundaries': [
        'error',
        {
          depConstraints: [
            { sourceTag: 'scope:web', onlyDependOnLibsWithTags: ['scope:util'] },
          ],
        },
      ],
    },
  },
];
